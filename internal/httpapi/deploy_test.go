package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O deploy no Vercel usa o preset Container: um `Dockerfile.vercel` na raiz
// (que tem precedência sobre a detecção automática do preset Go, por causa do
// go.mod) e o router do Vercel mandando tráfego para a porta definida na env
// PORT do projeto. Este teste é barato e impede quebrar o deploy ao mexer nos
// Dockerfiles — o erro só apareceria num 502 em produção.
func TestVercelDockerfileBuildsServer(t *testing.T) {
	raw, err := os.ReadFile("../../Dockerfile.vercel")
	if err != nil {
		t.Fatalf("Dockerfile.vercel ausente: %v", err)
	}
	src := string(raw)

	for _, want := range []string{
		"./cmd/server",  // constrói o servidor HTTP, não o healthcheck do compose
		"EXPOSE 8080",   // porta que o PORT do projeto vai apontar
		"ENTRYPOINT",    // a imagem precisa iniciar o servidor sozinha
		"distroless",    // imagem final enxuta, sem shell
		"USER nonroot",  // distroless nonroot não abre porta privilegiada
		"ENV PORT=8080", // default local; o Vercel sobrescreve pela env do projeto
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("Dockerfile.vercel não tem %q", want)
		}
	}

	// A imagem do Vercel não deve depender do binário de healthcheck do compose:
	// o /healthz é uma rota HTTP servida pelo próprio servidor.
	if strings.Contains(src, "flagforge-health") {
		t.Fatalf("Dockerfile.vercel não precisa do binário de healthcheck do compose")
	}
}

// O passo a passo de deploy é o que sobra dele depois que o container sobe:
// sem as variáveis certas o servidor nem inicia (FLAGFORGE_API_KEYS é
// obrigatória) ou cai no repositório em memória (FLAGFORGE_DATABASE_URL).
// Este teste trava a doc contra os nomes reais lidos em cmd/server/main.go.
func TestDeployDocCoversRequiredConfig(t *testing.T) {
	raw, err := os.ReadFile("../../docs/deploy.md")
	if err != nil {
		t.Fatalf("docs/deploy.md ausente: %v", err)
	}
	doc := string(raw)

	for _, want := range []string{
		"FLAGFORGE_API_KEYS",
		"FLAGFORGE_DATABASE_URL",
		"PORT=8080",
		"/healthz",
		"Session pooler", // conexão IPv4 do Supabase; a direta é IPv6-only
		"7 dias",         // pausa do projeto free do Supabase
		"stateless",      // rate limit e cache são por instância no Vercel
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("docs/deploy.md não explica %q", want)
		}
	}
}
