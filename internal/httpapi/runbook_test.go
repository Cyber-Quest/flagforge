package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O DoD do FLAG-23 é "outra pessoa executa o rollback seguindo só o runbook".
// Este teste é o proxy barato disso: os procedimentos críticos e os comandos
// exatos precisam estar no arquivo, e o README precisa apontar para ele.
func TestRunbookCoversIncidentProcedures(t *testing.T) {
	raw, err := os.ReadFile("../../docs/runbook.md")
	if err != nil {
		t.Fatalf("docs/runbook.md ausente: %v", err)
	}
	doc := string(raw)

	for _, want := range []string{
		"## 1. Rotação de API key",
		"## 2. Rollback",
		"## 3. Incidente de flag",
		"## 4. Incidente de disponibilidade",
		"FLAGFORGE_API_KEYS",        // a variável que o runbook manda editar
		"FLAGFORGE_DATABASE_URL",    // causa nº 1 de 500 no deploy
		"aws-1",                     // host do pooler que já causou 500
		"Promote to Production",     // rollback no Vercel sem build
		"git switch --detach",       // rollback local no compose
		`"enabled":false`,           // kill switch por API
		"GET /v1/audit",             // registro de quem mudou
		"401",                       // verificação de chave revogada
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("runbook não cobre %q", want)
		}
	}

	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("README ausente: %v", err)
	}
	if !strings.Contains(string(readme), "docs/runbook.md") {
		t.Fatalf("README não aponta para o runbook")
	}
}
