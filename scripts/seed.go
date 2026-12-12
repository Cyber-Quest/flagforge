//go:build ignore

// seed carrega as flags de demonstração via API, exercitando o mesmo caminho que
// um cliente real usaria (auth, validação, auditoria).
//
//	go run ./scripts/seed.go
//
// Variáveis:
//
//	FLAGFORGE_URL  default http://localhost:8080
//	FLAGFORGE_KEY  API key com escopo write (obrigatória)
//	FLAGFORGE_PROJECT  default seed
package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type seedFlag struct {
	Key        string
	Body       string
	WantCreate bool
}

func main() {
	base := strings.TrimRight(env("FLAGFORGE_URL", "http://localhost:8080"), "/")
	key := os.Getenv("FLAGFORGE_KEY")
	if key == "" {
		fail("FLAGFORGE_KEY não definida (chave com escopo write)")
	}
	project := env("FLAGFORGE_PROJECT", "seed")

	flags := []seedFlag{
		// 1. Booleana, rollout parcial: o caso clássico de release gradual.
		{Key: "checkout-v2", Body: `{"key":"checkout-v2","kind":"bool","enabled":true,"rollout":50}`},
		// 2. String com variações: experimento de texto.
		{Key: "banner-cta", Body: `{"key":"banner-cta","kind":"string","enabled":true,"rollout":100,` +
			`"default":"comprar","variations":["comprar","comprar-agora"]}`},
		// 3. Número com regra de segmento: o caso do FLAG-4.
		{Key: "pricing-limit", Body: `{"key":"pricing-limit","kind":"number","enabled":true,"rollout":100,` +
			`"default":10,"segments":[{"match":{"plan":"pro"},"enabled":true,"value":100}]}`},
	}

	client := &http.Client{Timeout: 10 * time.Second}
	for _, f := range flags {
		status, body := do(client, "POST", fmt.Sprintf("%s/v1/projects/%s/flags", base, project), key, f.Body)
		switch {
		case status == 201:
			fmt.Printf("criada  %s/%s\n", project, f.Key)
		case status == 409:
			fmt.Printf("existe  %s/%s (ok)\n", project, f.Key)
		default:
			fail(fmt.Sprintf("criar %s: %d %s", f.Key, status, body))
		}
	}

	status, body := do(client, "GET", fmt.Sprintf("%s/v1/projects/%s/flags/pricing-limit/variation?user=alice&segment=plan:pro", base, project), key, "")
	if status != 200 {
		fail(fmt.Sprintf("avaliar pricing-limit: %d %s", status, body))
	}
	fmt.Printf("avaliação pricing-limit(plan=pro): %s\n", strings.TrimSpace(body))
	fmt.Println("seed ok")
}

func do(c *http.Client, method, url, key, body string) (int, string) {
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		fail(err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		fail(fmt.Sprintf("%s %s: %v", method, url, err))
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "seed:", msg)
	os.Exit(1)
}
