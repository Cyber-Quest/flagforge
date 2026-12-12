package httpapi

import (
	"strings"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/ratelimit"
)

func newLimitedServer(t *testing.T) *Server {
	t.Helper()
	kr, err := auth.ParseKeyring("admin:*:sk_admin_0123456789abcdef;reader:read:sk_read_0123456789abcdef")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	return NewServer(NewMemRepo()).
		WithAuth(kr).
		WithAudit(NewMemAudit()).
		WithRateLimit(ratelimit.New(2, 2, nil))
}

// Rajada além do burst devolve 429 com headers de limite.
func TestRateLimitBurst(t *testing.T) {
	s := newLimitedServer(t)
	var lastStatus int
	var lastHeaders map[string]string
	for i := 0; i < 4; i++ {
		status, _, headers := s.handleFull("GET", "/v1/projects/p1/flags/x", "Bearer sk_read_0123456789abcdef", "")
		lastStatus, lastHeaders = status, headers
	}
	if lastStatus != 429 {
		t.Fatalf("status = %d, quer 429", lastStatus)
	}
	if lastHeaders["Retry-After"] == "" {
		t.Fatalf("429 sem Retry-After: %v", lastHeaders)
	}
	if lastHeaders["X-RateLimit-Limit"] != "2" {
		t.Fatalf("X-RateLimit-Limit = %q", lastHeaders["X-RateLimit-Limit"])
	}
	if lastHeaders["X-RateLimit-Remaining"] != "0" {
		t.Fatalf("X-RateLimit-Remaining = %q, quer 0", lastHeaders["X-RateLimit-Remaining"])
	}
}

// A resposta normal carrega os headers de limite com o que restou.
func TestRateLimitHeadersOnSuccess(t *testing.T) {
	s := newLimitedServer(t)
	status, _, headers := s.handleFull("GET", "/v1/projects/p1/flags/x", "Bearer sk_read_0123456789abcdef", "")
	if status != 404 {
		t.Fatalf("status = %d (flag não existe), quer 404", status)
	}
	// O limite vale mesmo para 404: a chave usou um token.
	if headers["X-RateLimit-Remaining"] != "1" {
		t.Fatalf("remaining = %q, quer 1", headers["X-RateLimit-Remaining"])
	}
}

// Buckets são por chave: a rajada de uma não consome a outra.
func TestRateLimitPerKey(t *testing.T) {
	s := newLimitedServer(t)
	for i := 0; i < 3; i++ {
		s.handleFull("GET", "/v1/projects/p1/flags/x", "Bearer sk_read_0123456789abcdef", "")
	}
	status, _, _ := s.handleFull("GET", "/v1/projects/p1/flags/x", "Bearer sk_admin_0123456789abcdef", "")
	if status == 429 {
		t.Fatalf("chave admin não deveria estar limitada pela leitura")
	}
}

// Escrita também é limitada — e a resposta 429 não entra na auditoria.
func TestRateLimitWriteNotAudited(t *testing.T) {
	s := newLimitedServer(t)
	var status int
	for i := 0; i < 4; i++ {
		status, _, _ = s.handleFull("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef",
			`{"key":"f`+strings.Repeat("a", i)+`","kind":"bool"}`)
	}
	if status != 429 {
		t.Fatalf("status = %d, quer 429", status)
	}
	if got := len(s.audit.List()); got > 2 {
		t.Fatalf("requests limitados entraram na auditoria: %d", got)
	}
}

// Health e schema não consomem limite (e não exigem chave).
func TestRateLimitSkipsPublic(t *testing.T) {
	s := newLimitedServer(t)
	for i := 0; i < 10; i++ {
		if status, _, _ := s.handleFull("GET", "/healthz", "", ""); status != 200 {
			t.Fatalf("healthz = %d", status)
		}
	}
}
