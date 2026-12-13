package httpapi

import (
	"testing"
)

func migrationFiles(t *testing.T) []string {
	t.Helper()
	names, err := migrationFileNames()
	if err != nil {
		t.Fatalf("listar migrações: %v", err)
	}
	return names
}

// Cada deploy no Vercel é um container novo: se as migrações forem reexecutadas,
// todo boot emite DDL, o PostgREST do Supabase tenta recarregar o schema cache e
// registra erro (bug FLAG-33). Migração aplicada não roda de novo.
func TestMigrateAppliesOnlyOnce(t *testing.T) {
	db := testDB(t) // testDB já aplicou as migrações

	applied, err := migrate(db)
	if err != nil {
		t.Fatalf("segunda execução: %v", err)
	}
	if applied != 0 {
		t.Fatalf("segunda execução aplicou %d migrações, quer 0", applied)
	}

	// O registro precisa existir para cada arquivo de migração do embed.
	var records int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&records); err != nil {
		t.Fatalf("contar schema_migrations: %v", err)
	}
	files := migrationFiles(t)
	if records != len(files) {
		t.Fatalf("schema_migrations tem %d registros, quer %d (um por arquivo)", records, len(files))
	}
}
