package httpapi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/cache"
	"github.com/Cyber-Quest/flagforge/internal/engine"
)

// WithCache liga o cache local de flags (FLAG-14). Invalidar acontece em toda
// escrita aceita — o mesmo ponto que registra a auditoria.
func (s *Server) WithCache(c *cache.Cache) *Server {
	s.cache = c
	if s.metrics != nil {
		c.OnGet(s.metrics.observeCache)
	}
	return s
}

// revisionJSON responde GET /v1/revision.
func (s *Server) revisionJSON() (int, string) {
	rev := ""
	if s.cache != nil {
		rev = s.cache.Revision()
	}
	b, _ := json.Marshal(map[string]string{"revision": rev})
	return 200, string(b)
}

// cacheSource adapta o Repo ao Source do cache.
type cacheSource struct{ repo Repo }

// NewCacheFor monta o cache do servidor sobre um Repo.
func NewCacheFor(repo Repo, ttl time.Duration) *cache.Cache {
	return cache.New(cacheSource{repo: repo}, ttl, nil)
}

func (c cacheSource) Get(project, key string) (engine.Flag, bool) {
	rec, ok := c.repo.Get(project, key)
	if !ok {
		return engine.Flag{}, false
	}
	return toEngineFlag(rec), true
}

func (c cacheSource) List(project string) []engine.Flag {
	var out []engine.Flag
	for _, rec := range c.repo.List(project) {
		out = append(out, toEngineFlag(rec))
	}
	return out
}

// isRevisionPath identifica a rota de revision.
func isRevisionPath(path string) bool {
	return strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/") == "/v1/revision"
}
