// Command health faz GET /healthz e sai 0 quando a API responde 200.
//
// Existe porque a imagem final é distroless (sem shell, sem curl/wget): o
// healthcheck do compose precisa de um binário próprio.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	url := os.Getenv("FLAGFORGE_HEALTH_URL")
	if url == "" {
		url = "http://127.0.0.1:8080/healthz"
	}
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "health:", err)
		os.Exit(1)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "health: status %d\n", res.StatusCode)
		os.Exit(1)
	}
}
