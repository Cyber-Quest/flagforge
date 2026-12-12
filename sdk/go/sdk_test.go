package sdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

// O SDK precisa continuar respondendo com o último snapshot quando o servidor
// cai — é o DoD do FLAG-16 ("com Postgres fora, o SDK segue respondendo").
func TestSDKFallsBackToLastSnapshot(t *testing.T) {
	var up atomic.Bool
	up.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		switch r.URL.Path {
		case "/v1/revision":
			w.Write([]byte(`{"revision":"r1"}`))
		case "/v1/projects/p1/flags/checkout/variation":
			w.Write([]byte(`{"key":"checkout","enabled":true,"variation":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p1", APIKey: "k", PollInterval: time.Millisecond})
	ctx := context.Background()

	got, err := c.Bool(ctx, "checkout", engine.Context{UserID: "u-1"})
	if err != nil || !got {
		t.Fatalf("primeira avaliação: %v %v", got, err)
	}

	// Servidor cai: o SDK usa o último snapshot.
	up.Store(false)
	got, err = c.Bool(ctx, "checkout", engine.Context{UserID: "u-1"})
	if err != nil {
		t.Fatalf("deveria usar o snapshot, veio erro: %v", err)
	}
	if !got {
		t.Fatalf("snapshot deveria manter a flag ligada")
	}
}

// Sem nenhum snapshot, o erro precisa ser explícito (não "false" silencioso).
func TestSDKErrorsWhenNothingCached(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p1", APIKey: "k"})
	if _, err := c.Bool(context.Background(), "checkout", engine.Context{UserID: "u"}); err == nil {
		t.Fatalf("sem snapshot deveria devolver erro")
	}
}

// Polling: quando a revision muda, o SDK recarrega; quando não muda, não
// refaz a consulta de avaliação.
func TestSDKPollingReloadsOnRevisionChange(t *testing.T) {
	var rev atomic.Value
	rev.Store("r1")
	var variationCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/revision" {
			w.Write([]byte(`{"revision":"` + rev.Load().(string) + `"}`))
			return
		}
		variationCalls.Add(1)
		w.Write([]byte(`{"key":"checkout","enabled":true,"variation":true}`))
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p1", APIKey: "k", PollInterval: 5 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.Start(ctx)
	defer c.Stop()

	// aquecimento
	if _, err := c.Bool(ctx, "checkout", engine.Context{UserID: "u"}); err != nil {
		t.Fatalf("aquecimento: %v", err)
	}
	before := variationCalls.Load()
	time.Sleep(30 * time.Millisecond) // mesma revision: nada novo
	after := variationCalls.Load()
	if after != before {
		t.Fatalf("polling recarregou sem mudança de revision: %d -> %d", before, after)
	}

	rev.Store("r2")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := c.Bool(ctx, "checkout", engine.Context{UserID: "u"}); err != nil {
			t.Fatalf("após revision nova: %v", err)
		}
		if c.LastRevision() == "r2" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("SDK não acompanhou a revision r2")
}

// O caminho local decide variação sem rede quando já há snapshot.
func TestSDKDecidesVariationFromSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/revision":
			w.Write([]byte(`{"revision":"r9"}`))
		case r.URL.Path == "/v1/projects/p1/flags/cor/variation":
			w.Write([]byte(`{"key":"cor","enabled":true,"variation":"azul"}`))
		case r.URL.Path == "/v1/projects/p1/flags/preco/variation":
			w.Write([]byte(`{"key":"preco","enabled":true,"variation":42.5}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p1", APIKey: "k"})
	ctx := context.Background()
	v, err := c.String(ctx, "cor", engine.Context{UserID: "u"})
	if err != nil {
		t.Fatalf("string: %v", err)
	}
	if v != "azul" {
		t.Fatalf("variação = %q, quer azul", v)
	}
	n, err := c.Number(ctx, "preco", engine.Context{UserID: "u"})
	if err != nil {
		t.Fatalf("number: %v", err)
	}
	if n != 42.5 {
		t.Fatalf("número = %v, quer 42.5", n)
	}
}
