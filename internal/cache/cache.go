// Package cache guarda snapshots de flags com TTL e versiona o estado.
//
// O problema que ele resolve: o avaliador consultava o banco a cada request.
// Com TTL, N requests viram 1 query até o tempo expirar; com Invalidate, uma
// escrita derruba o snapshot na hora e a `revision` muda, o que permite ao
// consumidor (SDK, FLAG-16) saber que precisa recarregar.
package cache

import (
	"hash/fnv"
	"strconv"
	"sync"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

// Source é de onde o cache carrega os dados (o Repo do servidor).
type Source interface {
	Get(project, key string) (engine.Flag, bool)
	List(project string) []engine.Flag
}

type entry struct {
	flag    engine.Flag
	found   bool
	expires time.Time
}

// Cache é o cache de flags por (project, key) com TTL e revision.
type Cache struct {
	mu     sync.RWMutex
	source Source
	ttl    time.Duration
	now    func() time.Time
	data   map[string]entry
	rev    uint64
}

// New cria o cache. `now` nulo usa time.Now (injetável para teste).
func New(source Source, ttl time.Duration, now func() time.Time) *Cache {
	if now == nil {
		now = time.Now
	}
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &Cache{
		source: source,
		ttl:    ttl,
		now:    now,
		data:   map[string]entry{},
		rev:    1,
	}
}

func key(project, flag string) string { return project + "\x00" + flag }

// Get devolve a flag do cache, carregando do Source quando expirou.
//
// Flag inexistente também é cacheada (negative caching): sem isso, um cliente
// pedindo uma flag que não existe martelaria o banco a cada request.
func (c *Cache) Get(project, name string) (engine.Flag, bool) {
	k := key(project, name)
	c.mu.RLock()
	e, ok := c.data[k]
	c.mu.RUnlock()
	if ok && c.now().Before(e.expires) {
		return e.flag, e.found
	}

	flag, found := c.source.Get(project, name)
	c.mu.Lock()
	c.data[k] = entry{flag: flag, found: found, expires: c.now().Add(c.ttl)}
	c.mu.Unlock()
	return flag, found
}

// Invalidate derruba o snapshot do projeto e avança a revision.
func (c *Cache) Invalidate(project string) {
	prefix := project + "\x00"
	c.mu.Lock()
	for k := range c.data {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(c.data, k)
		}
	}
	c.advanceLocked()
	c.mu.Unlock()
}

// Revision é o identificador textual do estado atual. Muda a cada escrita e a
// cada Invalidate; é o que o cliente compara para saber se o snapshot é velho.
func (c *Cache) Revision() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.FormatUint(c.rev, 10)))
	return strconv.FormatUint(h.Sum64(), 36)
}

// advanceLocked incrementa a revision. Deve ser chamado com mu.
func (c *Cache) advanceLocked() {
	c.rev++
}

// Len é o tamanho atual do cache (usado em métricas do FLAG-19).
func (c *Cache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.data)
}
