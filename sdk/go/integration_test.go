package sdk

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/engine"
	"github.com/Cyber-Quest/flagforge/internal/httpapi"
)

// Este é o teste que faltava: SDK falando com o servidor DE VERDADE, com a
// query montada por url.Values.Encode (":" -> "%3A").
//
// O bug do deploy público (FLAG-21) passou por dois testes: os testes do
// servidor mandavam "plan:pro" cru e os do SDK falavam com um servidor falso.
// A combinação real quebrava: a API fazia split manual sem URL-decode e
// devolvia o default em vez do valor da regra de segmento.
func TestSDKSegmentsAgainstRealServer(t *testing.T) {
	repo := httpapi.NewMemRepo()
	kr, err := auth.ParseKeyring("admin:*:sk_test_0123456789abcdef")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	repo.Put("p1", httpapi.Record{
		Project: "p1",
		Key:     "pricing-limit",
		Enabled: true,
		Rollout: 100,
		Kind:    "number",
		Default: engine.Variant{Kind: engine.KindNumber, Num: 10},
		Segments: []engine.SegmentRule{{
			Match:   map[string]string{"plan": "pro"},
			Enabled: true,
			Value:   engine.Variant{Kind: engine.KindNumber, Num: 100},
		}},
	})

	srv := httptest.NewServer(httpapi.NewServer(repo).WithAuth(kr).Handler())
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Project: "p1", APIKey: "sk_test_0123456789abcdef"})
	ctx := context.Background()

	pro, err := c.Number(ctx, "pricing-limit", engine.Context{
		UserID:   "alice",
		Segments: map[string]string{"plan": "pro"},
	})
	if err != nil {
		t.Fatalf("plan=pro: %v", err)
	}
	if pro != 100 {
		t.Fatalf("plan=pro = %v, quer 100 (a regra de segmento precisa vencer o default)", pro)
	}

	free, err := c.Number(ctx, "pricing-limit", engine.Context{
		UserID:   "alice",
		Segments: map[string]string{"plan": "free"},
	})
	if err != nil {
		t.Fatalf("plan=free: %v", err)
	}
	if free != 10 {
		t.Fatalf("plan=free = %v, quer 10 (default)", free)
	}
}
