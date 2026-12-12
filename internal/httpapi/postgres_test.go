package httpapi

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

// O PostgresRepo precisa manter o contrato do Store: estes são os mesmos
// testes de comportamento do MemRepo, agora contra o banco.
//
// Sem FLAGFORGE_TEST_DSN o teste é pulado; o CI roda com service container.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("FLAGFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("FLAGFORGE_TEST_DSN não definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	ctx := context.Background()
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE project_flags, audit_log`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func variantOf(v any) engine.Variant {
	switch x := v.(type) {
	case bool:
		return engine.Variant{Kind: engine.KindBool, Bool: x}
	case string:
		return engine.Variant{Kind: engine.KindString, Str: x}
	case float64:
		return engine.Variant{Kind: engine.KindNumber, Num: x}
	}
	return engine.Variant{}
}

func segmentRules() []engine.SegmentRule {
	return []engine.SegmentRule{
		{Match: map[string]string{"plan": "pro"}, Enabled: true, Value: variantOf("pro")},
		{Match: map[string]string{"region": "BR"}, Enabled: true, Value: variantOf("br")},
	}
}

func TestPostgresRepoContract(t *testing.T) {
	db := testDB(t)
	repo := NewPostgresRepo(db)

	if _, ok := repo.Get("p1", "x"); ok {
		t.Fatalf("flag inexistente deveria devolver false")
	}

	rec := Record{Project: "p1", Key: "checkout", Enabled: true, Rollout: 50, Kind: "bool", Version: 1}
	rec.Default = variantOf(true)
	if err := repo.Put("p1", rec); err != nil {
		t.Fatalf("put: %v", err)
	}

	got, ok := repo.Get("p1", "checkout")
	if !ok {
		t.Fatalf("get não achou")
	}
	if got.Rollout != 50 || !got.Enabled || got.Kind != "bool" || got.Version != 1 {
		t.Fatalf("round-trip errado: %+v", got)
	}

	got.Rollout = 80
	got.Version = 2
	if err := repo.Put("p1", got); err != nil {
		t.Fatalf("put update: %v", err)
	}
	again, _ := repo.Get("p1", "checkout")
	if again.Rollout != 80 || again.Version != 2 {
		t.Fatalf("update não persistiu: %+v", again)
	}

	list := repo.List("p1")
	if len(list) != 1 || list[0].Key != "checkout" {
		t.Fatalf("list errado: %+v", list)
	}
	if len(repo.List("outro")) != 0 {
		t.Fatalf("list de outro projeto deveria vir vazio")
	}
}

// Variações e segmentos precisam de round-trip fiel, inclusive a ORDEM dos
// segmentos (a ordem é a precedência do FLAG-4).
func TestPostgresRepoPreservesSegmentsAndVariants(t *testing.T) {
	db := testDB(t)
	repo := NewPostgresRepo(db)

	rec := Record{
		Project: "p1", Key: "banner", Kind: "string", Enabled: true, Rollout: 100, Version: 1,
		Default:    variantOf("controle"),
		Variations: []engine.Variant{variantOf("controle"), variantOf("azul"), variantOf("verde")},
		Segments:   segmentRules(),
	}
	if err := repo.Put("p1", rec); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, ok := repo.Get("p1", "banner")
	if !ok {
		t.Fatalf("get não achou")
	}
	if len(got.Variations) != 3 {
		t.Fatalf("variações = %d, quer 3", len(got.Variations))
	}
	if len(got.Segments) != 2 {
		t.Fatalf("segmentos = %d, quer 2", len(got.Segments))
	}
	if got.Segments[0].Match["plan"] != "pro" {
		t.Fatalf("ordem dos segmentos não preservada: %+v", got.Segments)
	}
	if got.Segments[1].Match["region"] != "BR" {
		t.Fatalf("segundo segmento errado: %+v", got.Segments[1])
	}
}

// A migração é idempotente.
func TestMigrateIsIdempotent(t *testing.T) {
	db := testDB(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("segunda migração falhou: %v", err)
	}
}

// A auditoria em Postgres é append-only por construção: o trigger bloqueia
// UPDATE/DELETE no nível do banco, não só na API.
func TestPostgresAuditAppendOnly(t *testing.T) {
	db := testDB(t)
	audit := NewPostgresAudit(db)

	audit.Append(Entry{Actor: "admin", Action: "create", Project: "p1", Key: "x", To: map[string]any{"rollout": 10}})
	audit.Append(Entry{Actor: "admin", Action: "update", Project: "p1", Key: "x", To: map[string]any{"rollout": 20}})

	entries := audit.List()
	if len(entries) != 2 {
		t.Fatalf("entradas = %d, quer 2", len(entries))
	}
	if entries[0].Actor != "admin" || entries[0].Action != "create" {
		t.Fatalf("entrada errada: %+v", entries[0])
	}
	if entries[0].At.IsZero() {
		t.Fatalf("timestamp não preenchido")
	}

	// O banco recusa mutação da trilha.
	if _, err := db.Exec(`UPDATE audit_log SET actor = 'adulterado'`); err == nil {
		t.Fatalf("UPDATE em audit_log deveria ser bloqueado pelo trigger")
	}
	if _, err := db.Exec(`DELETE FROM audit_log`); err == nil {
		t.Fatalf("DELETE em audit_log deveria ser bloqueado pelo trigger")
	}
}

// O schema tem a constraint de versão usada no controle otimista (409).
func TestSchemaHasVersionGuard(t *testing.T) {
	db := testDB(t)
	var def string
	err := db.QueryRow(`SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'project_flags_version_positive'`).Scan(&def)
	if err != nil {
		t.Fatalf("constraint de versão ausente: %v", err)
	}
	if def == "" {
		t.Fatalf("constraint vazia")
	}
}
