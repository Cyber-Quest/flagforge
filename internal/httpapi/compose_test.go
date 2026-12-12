package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O compose precisa manter o que o card promete: um comando sobe tudo e o
// seed carrega 3 flags. Este teste é barato e pega o compose quebrando no
// renomear de um serviço ou na perda do seed.
func TestComposeWiring(t *testing.T) {
	raw, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatalf("compose.yaml ausente: %v", err)
	}
	spec := string(raw)

	for _, want := range []string{
		"postgres:", "api:", "seed:",
		"FLAGFORGE_DATABASE_URL", "FLAGFORGE_API_KEYS",
		"scripts/seed.go",
		"condition: service_healthy",
	} {
		if !strings.Contains(spec, want) {
			t.Fatalf("compose.yaml não tem %q", want)
		}
	}
}

// O seed precisa carregar exatamente 3 flags (DoD do FLAG-15) e uma delas com
// regra de segmento, para exercitar o FLAG-4 de ponta a ponta.
func TestSeedLoadsThreeFlags(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/seed.go")
	if err != nil {
		t.Fatalf("scripts/seed.go ausente: %v", err)
	}
	src := string(raw)

	flags := strings.Count(src, `{Key: "`)
	if flags != 3 {
		t.Fatalf("seed define %d flags, quer 3", flags)
	}
	if !strings.Contains(src, `"plan":"pro"`) {
		t.Fatalf("seed não exercita regra de segmento")
	}
	// As três variações de kind precisam aparecer.
	for _, kind := range []string{`"kind":"bool"`, `"kind":"string"`, `"kind":"number"`} {
		if !strings.Contains(src, kind) {
			t.Fatalf("seed não cobre %s", kind)
		}
	}
}

// O Dockerfile precisa gerar os dois binários que o compose usa (servidor e
// healthcheck distroless).
func TestDockerfileBuildsHealthBinary(t *testing.T) {
	raw, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatalf("Dockerfile ausente: %v", err)
	}
	src := string(raw)
	for _, want := range []string{"cmd/health", "ENTRYPOINT", "flagforge-health"} {
		if !strings.Contains(src, want) {
			t.Fatalf("Dockerfile não menciona %q", want)
		}
	}
}
