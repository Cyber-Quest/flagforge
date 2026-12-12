package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/cache"
)

// countingRepo conta as consultas para provar que a avaliação não bate no banco
// a cada request.
type countingRepo struct {
	inner Repo
	gets  int
}

func (c *countingRepo) Get(project, key string) (Record, bool) {
	c.gets++
	return c.inner.Get(project, key)
}

func (c *countingRepo) List(project string) []Record { return c.inner.List(project) }
func (c *countingRepo) Put(project string, r Record) error {
	return c.inner.Put(project, r)
}

func newCachedServer(t *testing.T) (*Server, *countingRepo) {
	t.Helper()
	kr, err := auth.ParseKeyring("admin:*:sk_admin_0123456789abcdef")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	repo := &countingRepo{inner: NewMemRepo()}
	s := NewServer(repo).WithAuth(kr).WithAudit(NewMemAudit())
	s = s.WithCache(cache.New(cacheSource{repo: repo}, 0, nil))
	return s, repo
}

const authHeader = "Bearer sk_admin_0123456789abcdef"

// DoD do FLAG-14: avaliação não faz 1 query por request.
func TestVariationUsesCache(t *testing.T) {
	s, repo := newCachedServer(t)
	s.HandleAuth("POST", "/v1/projects/p1/flags", authHeader,
		`{"key":"checkout","kind":"bool","enabled":true,"rollout":100}`)

	base := repo.gets
	for i := 0; i < 20; i++ {
		status, body := s.HandleAuth("GET", "/v1/projects/p1/flags/checkout/variation?user=u-1", authHeader, "")
		if status != 200 {
			t.Fatalf("status = %d: %s", status, body)
		}
	}
	// 20 avaliações devem custar no máximo 1 consulta ao repositório.
	if repo.gets-base > 1 {
		t.Fatalf("20 avaliações fizeram %d consultas ao repositório", repo.gets-base)
	}
}

// Uma escrita invalida o snapshot e a revision muda.
func TestWriteInvalidatesAndBumpsRevision(t *testing.T) {
	s, _ := newCachedServer(t)
	s.HandleAuth("POST", "/v1/projects/p1/flags", authHeader,
		`{"key":"checkout","kind":"bool","enabled":true,"rollout":100}`)

	_, before := s.HandleAuth("GET", "/v1/revision", authHeader, "")
	_, body := s.HandleAuth("GET", "/v1/projects/p1/flags/checkout/variation?user=u-1", authHeader, "")
	var v1 map[string]any
	_ = json.Unmarshal([]byte(body), &v1)
	if v1["enabled"] != true {
		t.Fatalf("deveria começar ligada: %s", body)
	}

	// Desliga a flag
	status, _ := s.HandleAuth("PATCH", "/v1/projects/p1/flags/checkout", authHeader, `{"ifVersion":1,"enabled":false}`)
	if status != 200 {
		t.Fatalf("patch = %d", status)
	}

	_, after := s.HandleAuth("GET", "/v1/revision", authHeader, "")
	var rb, ra map[string]string
	_ = json.Unmarshal([]byte(before), &rb)
	_ = json.Unmarshal([]byte(after), &ra)
	if rb["revision"] == ra["revision"] {
		t.Fatalf("revision não mudou após escrita: %s", ra["revision"])
	}

	// A avaliação já enxerga o estado novo (snapshot invalidado).
	_, body = s.HandleAuth("GET", "/v1/projects/p1/flags/checkout/variation?user=u-1", authHeader, "")
	var v2 map[string]any
	_ = json.Unmarshal([]byte(body), &v2)
	if v2["enabled"] != false {
		t.Fatalf("avaliação não viu a escrita: %s", body)
	}
}

// /v1/revision é somente leitura.
func TestRevisionReadOnly(t *testing.T) {
	s, _ := newCachedServer(t)
	for _, m := range []string{"POST", "PATCH", "DELETE"} {
		if status, _ := s.HandleAuth(m, "/v1/revision", authHeader, ""); status != 405 {
			t.Fatalf("%s /v1/revision = %d, quer 405", m, status)
		}
	}
}
