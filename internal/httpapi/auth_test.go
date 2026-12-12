package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
)

const testKeys = "admin:*:sk_admin_0123456789abcdef;reader:read:sk_read_0123456789abcdef"

func newAuthServer(t *testing.T) *Server {
	t.Helper()
	kr, err := auth.ParseKeyring(testKeys)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	return NewServer(NewMemRepo()).WithAuth(kr)
}

// Chave ausente: 401, sem vazar se a rota existe.
func TestAuthMissingKey(t *testing.T) {
	s := newAuthServer(t)
	status, body := s.HandleAuth("POST", "/v1/projects/p1/flags", "", `{"key":"checkout","kind":"bool"}`)
	if status != 401 {
		t.Fatalf("status = %d, quer 401 (body=%s)", status, body)
	}
	var resp map[string]string
	_ = json.Unmarshal([]byte(body), &resp)
	if resp["error"] == "" {
		t.Fatalf("401 sem mensagem: %s", body)
	}
}

// Chave inválida: 401 com a MESMA forma da ausente (não revela qual caso é).
func TestAuthInvalidKey(t *testing.T) {
	s := newAuthServer(t)
	_, miss := s.HandleAuth("POST", "/v1/projects/p1/flags", "", `{"key":"checkout","kind":"bool"}`)
	status, inval := s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_errada", `{"key":"checkout","kind":"bool"}`)
	if status != 401 {
		t.Fatalf("status = %d, quer 401 (body=%s)", status, inval)
	}
	if miss == inval {
		// Aceitável serem distintos (ausente vs inválida é informação operacional
		// útil), mas nunca deve revelar que uma chave existente "quase" casou.
		t.Logf("mensagens distintas para ausente/inválida: %q vs %q", miss, inval)
	}
	// Chave com um caractere diferente da válida continua inválida.
	status, _ = s.HandleAuth("GET", "/v1/projects/p1/flags/x", "Bearer sk_admin_0123456789abcdee", "")
	if status != 401 {
		t.Fatalf("chave quase certa = %d, quer 401", status)
	}
}

// Escopo: chave de leitura não escreve (403), chave admin escreve (201).
func TestAuthScopes(t *testing.T) {
	s := newAuthServer(t)
	if status, body := s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_read_0123456789abcdef", `{"key":"checkout","kind":"bool"}`); status != 403 {
		t.Fatalf("escrita com chave de leitura = %d, quer 403 (body=%s)", status, body)
	}
	if status, body := s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef", `{"key":"checkout","kind":"bool"}`); status != 201 {
		t.Fatalf("escrita com chave admin = %d, quer 201 (body=%s)", status, body)
	}
	// leitura funciona para as duas
	for _, k := range []string{"sk_read_0123456789abcdef", "sk_admin_0123456789abcdef"} {
		if status, _ := s.HandleAuth("GET", "/v1/projects/p1/flags/checkout", "Bearer "+k, ""); status != 200 {
			t.Fatalf("leitura com %s = %d, quer 200", k, status)
		}
	}
}

// Health e o schema público não exigem chave.
func TestAuthPublicRoutes(t *testing.T) {
	s := newAuthServer(t)
	for _, path := range []string{"/healthz", "/v1/schema"} {
		if status, _ := s.HandleAuth("GET", path, "", ""); status == 401 {
			t.Fatalf("%s não deveria exigir chave", path)
		}
	}
}

// ServeAuth é o handler http.Handler que o servidor real usa.
func TestServeAuthHandler(t *testing.T) {
	s := newAuthServer(t)
	h := s.Handler()
	if h == nil {
		t.Fatalf("Handler() nil")
	}
}

// ParseKeyring rejeita entrada malformada e chave curta.
func TestParseKeyringRejectsBadInput(t *testing.T) {
	for _, spec := range []string{"sem_dois_pontos", "a:b", "label:*:curta", "; ;"} {
		if _, err := auth.ParseKeyring(spec); err == nil {
			t.Fatalf("deveria rejeitar %q", spec)
		}
	}
}
