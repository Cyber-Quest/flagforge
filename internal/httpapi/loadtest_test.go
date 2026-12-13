package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O DoD do FLAG-22 é "números reais, não estimativa". O teste barato garante
// que o script de carga continua sendo o que o card pede (200 rps constantes)
// e que o README publica a tabela de percentis — se alguém mudar o cenário, o
// número do README deixa de valer e o teste avisa.
func TestLoadTestScenarioMatchesCard(t *testing.T) {
	raw, err := os.ReadFile("../../loadtest/k6.js")
	if err != nil {
		t.Fatalf("loadtest/k6.js ausente: %v", err)
	}
	script := string(raw)

	for _, want := range []string{
		"constant-arrival-rate", // executor de taxa constante, não VUs fixas
		"rate: 200",
		"timeUnit: '1s'",
		"p(95)", // threshold de cauda
		"p(99)",
		"/variation",
		"http_req_failed",
		"BASE_URL",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("k6.js não tem %q", want)
		}
	}

	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("README ausente: %v", err)
	}
	doc := string(readme)
	for _, want := range []string{"p50", "p95", "p99", "200 rps"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("README não publica o relatório de carga (%q ausente)", want)
		}
	}
}
