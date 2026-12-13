package httpapi

import (
	"os"
	"strings"
	"testing"
)

// O README é a porta de entrada do projeto: se ele quebrar, ninguém descobre como
// usar. Dois defeitos reais já aconteceram lá: cercas de código perdendo o
// fechamento (o JSON da resposta virou título) e exemplo de SDK que não compila
// fora do módulo (engine.Context). Este teste trava os dois.
func TestReadmeIsUsable(t *testing.T) {
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("README ausente: %v", err)
	}
	doc := string(raw)

	// Cercas de código balanceadas: ``` abre/fecha em pares.
	fences := 0
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fences++
		}
	}
	if fences%2 != 0 {
		t.Fatalf("README tem %d cercas de código (ímpar): bloco aberto sem fechar", fences)
	}
	if strings.Contains(doc, "\n`ash") || strings.Contains(doc, "\n`\n") {
		t.Fatalf("cerca de código corrompida (backticks perdidos) no README")
	}

	for _, want := range []string{
		"## Para que serve",             // explicação do problema que resolve
		"## Como usar na sua aplicação", // exemplo por linguagem
		"flagsdk.Context{",              // API pública do SDK Go (bug FLAG-32)
		"FlagForge",                     // SDK TypeScript
		"ifVersion",                     // edição com concorrência otimista
		"plan%3Apro",                    // query com segmento percent-encoded
		"docker compose up --build",     // subir do zero
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("README não mostra %q", want)
		}
	}

	// O exemplo não pode voltar a usar o tipo interno (proibido fora do módulo).
	if strings.Contains(doc, "engine.Context") {
		t.Fatalf("README usa engine.Context, que não compila fora do módulo (ver FLAG-32)")
	}
}
