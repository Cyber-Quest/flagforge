package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O E5 depende de pessoa e de calendário, mas o material que não depende
// (baseline com números, kit do parceiro, plano de migração e template do case)
// pode e deve ser travado: se sumir, a fase vira conversa solta.
func TestE5MaterialIsComplete(t *testing.T) {
	cases := map[string][]string{
		"../../docs/e5/partner-kit.md": {
			"Perfil do parceiro",
			"Mensagem de abordagem",
			"Roteiro da conversa",
			"Critério de \"parceiro conseguido\"",
		},
		"../../docs/e5/partner.md": {
			"## Dor",
			"## Processo atual",
			"## Frequência",
			"## Migração proposta",
		},
		"../../docs/e5/linha-de-base.md": {
			"## Números a medir",
			"1,18 s",
			"26,7 s",
			"Flags em código",
		},
		"../../docs/e5/migracao.md": {
			"dia 0",
			"entrar desligada",
			"Acompanhamento (14 dias)",
			"GET /v1/audit",
		},
		"../../docs/e5/case-template.md": {
			"## Problema",
			"## Antes (baseline)",
			"## Depois (14 dias)",
			"## Trade-offs",
		},
	}

	for file, wants := range cases {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s ausente: %v", file, err)
		}
		doc := string(raw)
		for _, want := range wants {
			if !strings.Contains(doc, want) {
				t.Fatalf("%s não cobre %q", file, want)
			}
		}
	}
}

// A doc de atualização do FLAG-26 é a fonte do número; se ela perder as métricas
// medidas, o "antes" do E5 deixa de ter referência.
func TestBaselineDocKeepsMeasuredNumbers(t *testing.T) {
	raw, err := os.ReadFile("../../docs/updates/2026-12-13-linha-de-base.md")
	if err != nil {
		t.Fatalf("doc da linha de base ausente: %v", err)
	}
	doc := string(raw)
	for _, want := range []string{
		"1,18 s",   // kill switch em produção
		"26,7 s",   // rollback local
		"33,9 s",   // roll forward local
		"9 pontos", // flags em código
		"Método",
		"Trade-offs e limitações da medição",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("doc da linha de base não tem %q", want)
		}
	}
}
