package cache

import (
	"testing"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

type countingRepo struct {
	calls int
	data  map[string]engine.Flag
}

func (c *countingRepo) Get(project, key string) (engine.Flag, bool) {
	c.calls++
	f, ok := c.data[project+"/"+key]
	return f, ok
}

func (c *countingRepo) List(project string) []engine.Flag {
	c.calls++
	var out []engine.Flag
	for k, f := range c.data {
		if len(k) > len(project) && k[:len(project)+1] == project+"/" {
			out = append(out, f)
		}
	}
	return out
}

func TestCacheServesRepeatedReadsWithoutRepo(t *testing.T) {
	repo := &countingRepo{data: map[string]engine.Flag{"p1/checkout": {Enabled: true, Rollout: 100}}}
	now := time.Unix(1000, 0)
	c := New(repo, 30*time.Second, func() time.Time { return now })

	for i := 0; i < 10; i++ {
		f, ok := c.Get("p1", "checkout")
		if !ok || !f.Enabled {
			t.Fatalf("leitura %d falhou: %+v ok=%v", i, f, ok)
		}
	}
	if repo.calls != 1 {
		t.Fatalf("repo consultado %d vezes, quer 1 (cache por TTL)", repo.calls)
	}
}

func TestCacheExpiresAfterTTL(t *testing.T) {
	repo := &countingRepo{data: map[string]engine.Flag{"p1/checkout": {Enabled: true}}}
	now := time.Unix(1000, 0)
	c := New(repo, 30*time.Second, func() time.Time { return now })

	c.Get("p1", "checkout")
	now = now.Add(29 * time.Second)
	c.Get("p1", "checkout")
	if repo.calls != 1 {
		t.Fatalf("antes do TTL não deveria recarregar (calls=%d)", repo.calls)
	}
	now = now.Add(2 * time.Second)
	c.Get("p1", "checkout")
	if repo.calls != 2 {
		t.Fatalf("depois do TTL deveria recarregar (calls=%d)", repo.calls)
	}
}

// A revision muda quando uma escrita acontece: é o sinal que o SDK usa para
// saber que o snapshot em memória ficou velho.
func TestRevisionAdvancesOnWrite(t *testing.T) {
	repo := &countingRepo{data: map[string]engine.Flag{"p1/checkout": {Enabled: true}}}
	now := time.Unix(1000, 0)
	c := New(repo, 30*time.Second, func() time.Time { return now })

	r0 := c.Revision()
	if r0 == "" {
		t.Fatalf("revision vazia")
	}
	c.Invalidate("p1")
	r1 := c.Revision()
	if r1 == r0 {
		t.Fatalf("revision não mudou após invalidate: %s", r1)
	}
	// Revision estável enquanto nada muda.
	if c.Revision() != r1 {
		t.Fatalf("revision mudou sem escrita")
	}
}

// Invalidate força recarga imediata, ignorando o TTL.
func TestInvalidateBypassesTTL(t *testing.T) {
	repo := &countingRepo{data: map[string]engine.Flag{"p1/checkout": {Enabled: true}}}
	now := time.Unix(1000, 0)
	c := New(repo, 30*time.Second, func() time.Time { return now })

	c.Get("p1", "checkout")
	repo.data["p1/checkout"] = engine.Flag{Enabled: false}
	// ainda em cache: devolve o antigo
	if f, _ := c.Get("p1", "checkout"); !f.Enabled {
		t.Fatalf("deveria devolver o valor em cache")
	}
	c.Invalidate("p1")
	if f, _ := c.Get("p1", "checkout"); f.Enabled {
		t.Fatalf("após Invalidate deveria ler o valor novo")
	}
	if repo.calls != 2 {
		t.Fatalf("calls=%d, quer 2", repo.calls)
	}
}

// Flag inexistente também é cacheada (negative caching) para não martelar o banco.
func TestNegativeCaching(t *testing.T) {
	repo := &countingRepo{data: map[string]engine.Flag{}}
	now := time.Unix(1000, 0)
	c := New(repo, 30*time.Second, func() time.Time { return now })

	for i := 0; i < 5; i++ {
		if _, ok := c.Get("p1", "nada"); ok {
			t.Fatalf("flag inexistente devolveu ok")
		}
	}
	if repo.calls != 1 {
		t.Fatalf("calls=%d, quer 1 (negative caching)", repo.calls)
	}
}
