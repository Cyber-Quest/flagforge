package httpapi

import "sync"

// MemRepo é o Repo em memória: mapa nome->Record protegido por mutex.
// É o que roda hoje; o FLAG-13 troca por Postgres mantendo a interface.
type MemRepo struct {
	mu   sync.RWMutex
	data map[string]Record
}

func NewMemRepo() *MemRepo {
	return &MemRepo{data: map[string]Record{}}
}

func memKey(project, key string) string { return project + "/" + key }

func (m *MemRepo) Get(project, key string) (Record, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.data[memKey(project, key)]
	return r, ok
}

func (m *MemRepo) List(project string) []Record {
	m.mu.RLock()
	defer m.mu.RUnlock()
	prefix := project + "/"
	var out []Record
	for k, r := range m.data {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			out = append(out, r)
		}
	}
	return out
}

func (m *MemRepo) Put(project string, r Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[memKey(project, r.Key)] = r
	return nil
}
