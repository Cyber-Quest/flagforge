package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
)

// O spec OpenAPI precisa ser público e navegável: /docs (Swagger UI) e
// /openapi.yaml (o spec cru) sem API key — é documentação, não dado.
func TestDocsArePubliclyServed(t *testing.T) {
	kr, err := auth.ParseKeyring("admin:*:sk_docs_0123456789abcdef")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	h := NewServer(NewMemRepo()).WithAuth(kr).Handler()

	// Swagger UI
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if rec.Code != 200 {
		t.Fatalf("/docs = %d, quer 200 (público)", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("/docs Content-Type = %q, quer text/html", ct)
	}
	page := rec.Body.String()
	for _, want := range []string{"swagger", "/openapi.yaml", "flagforge"} {
		if !strings.Contains(page, want) {
			t.Fatalf("/docs não tem %q", want)
		}
	}

	// Spec cru
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
	if rec2.Code != 200 {
		t.Fatalf("/openapi.yaml = %d, quer 200 (público)", rec2.Code)
	}
	if ct := rec2.Header().Get("Content-Type"); !strings.Contains(ct, "yaml") {
		t.Fatalf("/openapi.yaml Content-Type = %q, quer yaml", ct)
	}
	spec := rec2.Body.String()
	for _, want := range []string{"openapi: 3.1.0", "https://flagforge-theta.vercel.app"} {
		if !strings.Contains(spec, want) {
			t.Fatalf("spec servido não tem %q", want)
		}
	}
}

// "com exemplo de request" é o pedido: cada operação de escrita e a avaliação
// precisam ter exemplo navegável no Swagger UI, com valores reais.
func TestOpenAPIHasConcreteExamples(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatalf("spec ausente: %v", err)
	}
	spec := string(raw)

	for _, want := range []string{
		"examples:",                          // blocos de exemplo
		"ifVersion: 1",                       // exemplo de PATCH
		"variation: 100",                     // exemplo de avaliação com segmento
		"banner-cta",                         // exemplo de variação string
		"plan:pro,region:BR",                 // exemplo de query de segmento
		"https://flagforge-theta.vercel.app", // server público declarado
		"url: /",                             // mesma origem: "Try it out" local e em prod
	} {
		if !strings.Contains(spec, want) {
			t.Fatalf("spec não tem %q", want)
		}
	}
}
