package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/Cyber-Quest/flagforge/internal/auth"
)

func newAuditServer(t *testing.T) (*Server, *MemAudit) {
	t.Helper()
	kr, err := auth.ParseKeyring("admin:*:sk_admin_0123456789abcdef")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	audit := NewMemAudit()
	return NewServer(NewMemRepo()).WithAuth(kr).WithAudit(audit), audit
}

// Toda escrita entra na auditoria com quem, quando, de e para.
func TestAuditRecordsWrites(t *testing.T) {
	s, audit := newAuditServer(t)

	status, _ := s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef",
		`{"key":"checkout","kind":"bool","rollout":10}`)
	if status != 201 {
		t.Fatalf("create = %d", status)
	}
	status, _ = s.HandleAuth("PATCH", "/v1/projects/p1/flags/checkout", "Bearer sk_admin_0123456789abcdef",
		`{"ifVersion":1,"rollout":50}`)
	if status != 200 {
		t.Fatalf("patch = %d", status)
	}

	entries := audit.List()
	if len(entries) < 2 {
		t.Fatalf("esperava 2 entradas de auditoria, veio %d", len(entries))
	}

	create := entries[0]
	if create.Action != "create" || create.Key != "checkout" || create.Project != "p1" {
		t.Fatalf("entrada de criação errada: %+v", create)
	}
	if create.Actor == "" {
		t.Fatalf("ator vazio na auditoria")
	}
	if create.At.IsZero() {
		t.Fatalf("timestamp vazio na auditoria")
	}

	patch := entries[1]
	if patch.Action != "update" {
		t.Fatalf("ação = %q, quer update", patch.Action)
	}
	if patch.From == nil || patch.To == nil {
		t.Fatalf("de/para ausente: %+v", patch)
	}
	if patch.From["rollout"] != 10 || patch.To["rollout"] != 50 {
		t.Fatalf("de/para errado: from=%v to=%v", patch.From["rollout"], patch.To["rollout"])
	}
}

// Leitura não gera auditoria — senão o /v1/audit se auto-alimentaria.
func TestAuditIgnoresReads(t *testing.T) {
	s, audit := newAuditServer(t)
	s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef", `{"key":"x","kind":"bool"}`)

	s.HandleAuth("GET", "/v1/projects/p1/flags/x", "Bearer sk_admin_0123456789abcdef", "")
	s.HandleAuth("GET", "/v1/projects/p1/flags/x/variation?user=u-1", "Bearer sk_admin_0123456789abcdef", "")

	if got := len(audit.List()); got != 1 {
		t.Fatalf("leituras geraram auditoria: %d entradas", got)
	}
}

// Escrita recusada (409/422) não entra na auditoria.
func TestAuditIgnoresRejectedWrites(t *testing.T) {
	s, audit := newAuditServer(t)
	s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef", `{"key":"x","kind":"bool"}`)
	before := len(audit.List())

	s.HandleAuth("PATCH", "/v1/projects/p1/flags/x", "Bearer sk_admin_0123456789abcdef", `{"ifVersion":9,"rollout":50}`)
	s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef", `{"key":"","kind":"bool"}`)

	if got := len(audit.List()); got != before {
		t.Fatalf("escrita recusada entrou na auditoria: %d -> %d", before, got)
	}
}

// GET /v1/audit devolve as entradas; append-only não tem campo editável.
func TestAuditEndpoint(t *testing.T) {
	s, _ := newAuditServer(t)
	s.HandleAuth("POST", "/v1/projects/p1/flags", "Bearer sk_admin_0123456789abcdef", `{"key":"x","kind":"bool"}`)

	status, body := s.HandleAuth("GET", "/v1/audit?project=p1", "Bearer sk_admin_0123456789abcdef", "")
	if status != 200 {
		t.Fatalf("audit = %d (%s)", status, body)
	}
	var resp struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("JSON inválido: %s", body)
	}
	if len(resp.Entries) != 1 {
		t.Fatalf("esperava 1 entrada, veio %d", len(resp.Entries))
	}
}

// A trilha é somente-leitura pela API: PATCH/DELETE em /v1/audit não existem.
func TestAuditIsAppendOnly(t *testing.T) {
	s, _ := newAuditServer(t)
	for _, method := range []string{"PATCH", "PUT", "DELETE"} {
		status, _ := s.HandleAuth(method, "/v1/audit", "Bearer sk_admin_0123456789abcdef", `{"id":"1"}`)
		if status == 200 || status == 201 {
			t.Fatalf("%s /v1/audit não deveria ser permitido", method)
		}
	}
}

// Entrada de auditoria é imutável: quem recebe List não consegue alterar a trilha.
func TestAuditEntriesAreCopies(t *testing.T) {
	audit := NewMemAudit()
	audit.Append(Entry{Project: "p1", Key: "x", Action: "create", Actor: "admin"})
	got := audit.List()
	got[0].Action = "adulterado"
	if audit.List()[0].Action != "create" {
		t.Fatalf("entrada da trilha foi mutada por referência")
	}
}
