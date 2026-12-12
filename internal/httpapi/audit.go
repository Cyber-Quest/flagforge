package httpapi

import (
	"sync"
	"time"
)

// Entry é uma linha da trilha de auditoria: quem mudou, de/para, quando.
// Não há campo editável: a API só expõe List (append-only) e o valor devolvido
// é sempre uma cópia.
type Entry struct {
	At      time.Time      `json:"at"`
	Actor   string         `json:"actor"`
	Action  string         `json:"action"`
	Project string         `json:"project"`
	Key     string         `json:"key"`
	From    map[string]any `json:"from,omitempty"`
	To      map[string]any `json:"to,omitempty"`
}

// Auditor registra escritas. A implementação em memória é a desta versão; a de
// Postgres entra com o FLAG-13 usando a mesma interface (INSERT apenas).
type Auditor interface {
	Append(e Entry)
	List() []Entry
}

// MemAudit é a trilha em memória: só append e leitura de cópia.
type MemAudit struct {
	mu      sync.RWMutex
	entries []Entry
}

func NewMemAudit() *MemAudit {
	return &MemAudit{}
}

func (m *MemAudit) Append(e Entry) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, e)
}

func (m *MemAudit) List() []Entry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Entry, len(m.entries))
	copy(out, m.entries)
	return out
}
