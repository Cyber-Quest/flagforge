package httpapi

import (
	"encoding/json"
	"net/url"
	"strings"
)

// record grava uma linha na trilha quando a escrita foi aceita.
func (s *Server) record(actor, action, project, key string, from, to map[string]any) {
	if s.audit == nil {
		return
	}
	s.audit.Append(Entry{Actor: actor, Action: action, Project: project, Key: key, From: from, To: to})
}

// snapshot transforma o Record no mapa "de/para" que vai para a trilha.
// Só campos de configuração: nada de segredo, e a cópia é nova a cada chamada.
func snapshot(r Record) map[string]any {
	out := map[string]any{
		"enabled": r.Enabled,
		"rollout": r.Rollout,
		"kind":    r.Kind,
		"default": r.Default,
		"version": r.Version,
	}
	if len(r.Variations) > 0 {
		out["variations"] = r.Variations
	}
	if len(r.Segments) > 0 {
		out["segments"] = r.Segments
	}
	return out
}

// auditList responde GET /v1/audit?project=&key=&limit=.
func (s *Server) auditList(path string) (int, string) {
	if s.audit == nil {
		return 200, `{"entries":[]}`
	}
	query := ""
	if i := strings.IndexByte(path, '?'); i >= 0 {
		query = path[i+1:]
	}
	q, _ := url.ParseQuery(query)
	project, key := q.Get("project"), q.Get("key")
	limit := 100
	if v := q.Get("limit"); v != "" {
		if n, err := atoi(v); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}

	entries := s.audit.List()
	filtered := make([]Entry, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- { // mais recente primeiro
		e := entries[i]
		if project != "" && e.Project != project {
			continue
		}
		if key != "" && e.Key != key {
			continue
		}
		filtered = append(filtered, e)
		if len(filtered) == limit {
			break
		}
	}
	b, _ := json.Marshal(map[string]any{"entries": filtered})
	return 200, string(b)
}

func atoi(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errInvalidInt
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0, errInvalidInt
		}
	}
	return n, nil
}

var errInvalidInt = &invalidIntError{}

type invalidIntError struct{}

func (*invalidIntError) Error() string { return "inteiro inválido" }
