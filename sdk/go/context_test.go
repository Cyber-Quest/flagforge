package sdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// O SDK tem que ser usável por quem importa de FORA do módulo: a API pública não
// pode exigir tipos de internal/engine (o Go proíbe importar `internal` de outro
// módulo). Este teste usa apenas o tipo público Context — era o que faltava.
func TestPublicContextIsUsable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/revision" {
			w.Write([]byte(`{"revision":"r1"}`))
			return
		}
		switch {
		case r.URL.Path == "/v1/projects/p/flags/texto/variation":
			w.Write([]byte(`{"key":"texto","enabled":true,"variation":"pro"}`))
		case r.URL.Path == "/v1/projects/p/flags/numero/variation":
			w.Write([]byte(`{"key":"numero","enabled":true,"variation":42.5}`))
		case r.URL.Path == "/v1/projects/p/flags/booleana/variation":
			w.Write([]byte(`{"key":"booleana","enabled":true,"variation":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p", APIKey: "k"})
	ctx := Context{
		UserID:   "u1",
		Segments: map[string]string{"plan": "pro"},
	}

	got, err := c.String(context.Background(), "texto", ctx)
	if err != nil {
		t.Fatalf("String: %v", err)
	}
	if got != "pro" {
		t.Fatalf("variação = %q, quer pro", got)
	}

	on, err := c.Bool(context.Background(), "booleana", ctx)
	if err != nil {
		t.Fatalf("Bool: %v", err)
	}
	if !on {
		t.Fatalf("Bool = false, quer true")
	}

	n, err := c.Number(context.Background(), "numero", ctx)
	if err != nil {
		t.Fatalf("Number: %v", err)
	}
	if n != 42.5 {
		t.Fatalf("Number = %v, quer 42.5", n)
	}
}
