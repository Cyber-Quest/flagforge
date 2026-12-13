package httpapi

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// migrationLockKey serializa a aplicação de migrações entre instâncias
// (no deploy várias podem iniciar ao mesmo tempo).
const migrationLockKey = int64(0x666c6167666f7267) // "flagforg"

// Migrate aplica as migrações embutidas que ainda não foram aplicadas.
//
// O controle fica em `schema_migrations`: sem ele, todo boot reexecutava o SQL
// inteiro. No deploy stateless cada container novo emitia DDL, o PostgREST do
// Supabase tentava recarregar o schema cache e registrava erro de schema exposto
// (bug FLAG-33) — além de custar tempo de boot.
func Migrate(db *sql.DB) error {
	_, err := migrate(db)
	return err
}

// migrate aplica o que falta e devolve quantas migrações foram aplicadas agora.
func migrate(db *sql.DB) (int, error) {
	ctx := context.Background()

	// Conexão dedicada: advisory lock é de sessão, não de pool.
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("conexão para migração: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return 0, fmt.Errorf("lock de migração: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, migrationLockKey)
	}()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return 0, fmt.Errorf("criar schema_migrations: %w", err)
	}

	names, err := migrationFileNames()
	if err != nil {
		return 0, err
	}

	applied := 0
	for _, name := range names {
		var done bool
		if err := conn.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
			return applied, fmt.Errorf("consultar migração %s: %w", name, err)
		}
		if done {
			continue
		}

		raw, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return applied, err
		}

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return applied, fmt.Errorf("transação da migração %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			_ = tx.Rollback()
			return applied, fmt.Errorf("migração %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback()
			return applied, fmt.Errorf("registrar migração %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return applied, fmt.Errorf("commit da migração %s: %w", name, err)
		}
		applied++
	}
	return applied, nil
}

// migrationFileNames devolve os arquivos embutidos em ordem de nome.
func migrationFileNames() ([]string, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// PostgresRepo implementa Repo sobre project_flags.
type PostgresRepo struct {
	db *sql.DB
}

func NewPostgresRepo(db *sql.DB) *PostgresRepo { return &PostgresRepo{db: db} }

func (r *PostgresRepo) Get(project, key string) (Record, bool) {
	var (
		rec                         Record
		defJSON, varsJSON, segsJSON []byte
	)
	err := r.db.QueryRow(`
		SELECT project, key, enabled, rollout, kind, default_value, variations, segments, version, updated_by
		FROM project_flags WHERE project = $1 AND key = $2`, project, key).
		Scan(&rec.Project, &rec.Key, &rec.Enabled, &rec.Rollout, &rec.Kind,
			&defJSON, &varsJSON, &segsJSON, &rec.Version, &rec.UpdatedBy)
	if err == sql.ErrNoRows || err != nil {
		return Record{}, false
	}
	rec.Default = variantFromJSON(defJSON)
	if len(varsJSON) > 0 {
		_ = json.Unmarshal(varsJSON, &rec.Variations)
	}
	if len(segsJSON) > 0 {
		_ = json.Unmarshal(segsJSON, &rec.Segments)
	}
	return rec, true
}

func (r *PostgresRepo) List(project string) []Record {
	rows, err := r.db.Query(`
		SELECT project, key, enabled, rollout, kind, default_value, variations, segments, version, updated_by
		FROM project_flags WHERE project = $1 ORDER BY key`, project)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		var (
			rec                         Record
			defJSON, varsJSON, segsJSON []byte
		)
		if err := rows.Scan(&rec.Project, &rec.Key, &rec.Enabled, &rec.Rollout, &rec.Kind,
			&defJSON, &varsJSON, &segsJSON, &rec.Version, &rec.UpdatedBy); err != nil {
			return nil
		}
		rec.Default = variantFromJSON(defJSON)
		if len(varsJSON) > 0 {
			_ = json.Unmarshal(varsJSON, &rec.Variations)
		}
		if len(segsJSON) > 0 {
			_ = json.Unmarshal(segsJSON, &rec.Segments)
		}
		out = append(out, rec)
	}
	return out
}

func (r *PostgresRepo) Put(project string, rec Record) error {
	defJSON, _ := json.Marshal(rec.Default)
	varsJSON, _ := json.Marshal(rec.Variations)
	segsJSON, _ := json.Marshal(rec.Segments)
	if string(defJSON) == "null" {
		defJSON = []byte("false")
	}
	_, err := r.db.Exec(`
		INSERT INTO project_flags (project, key, enabled, rollout, kind, default_value, variations, segments, version, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10, now())
		ON CONFLICT (project, key) DO UPDATE SET
			enabled = EXCLUDED.enabled, rollout = EXCLUDED.rollout, kind = EXCLUDED.kind,
			default_value = EXCLUDED.default_value, variations = EXCLUDED.variations,
			segments = EXCLUDED.segments, version = EXCLUDED.version,
			updated_by = EXCLUDED.updated_by, updated_at = now()`,
		project, rec.Key, rec.Enabled, rec.Rollout, rec.Kind,
		string(defJSON), string(varsJSON), string(segsJSON), rec.Version, rec.UpdatedBy)
	return err
}

// PostgresAudit implementa Auditor: apenas INSERT (o trigger do schema também
// bloqueia UPDATE/DELETE).
type PostgresAudit struct {
	db *sql.DB
}

func NewPostgresAudit(db *sql.DB) *PostgresAudit { return &PostgresAudit{db: db} }

func (a *PostgresAudit) Append(e Entry) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	fromJSON, _ := json.Marshal(e.From)
	toJSON, _ := json.Marshal(e.To)
	var f, t any
	if e.From != nil {
		f = string(fromJSON)
	}
	if e.To != nil {
		t = string(toJSON)
	}
	_, _ = a.db.Exec(`
		INSERT INTO audit_log (at, actor, action, project, key, from_value, to_value)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.At, e.Actor, e.Action, e.Project, e.Key, f, t)
}

func (a *PostgresAudit) List() []Entry {
	rows, err := a.db.Query(`
		SELECT at, actor, action, project, key, from_value, to_value
		FROM audit_log ORDER BY at ASC, id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []Entry
	for rows.Next() {
		var (
			e                Entry
			fromJSON, toJSON []byte
		)
		if err := rows.Scan(&e.At, &e.Actor, &e.Action, &e.Project, &e.Key, &fromJSON, &toJSON); err != nil {
			return nil
		}
		if len(fromJSON) > 0 {
			_ = json.Unmarshal(fromJSON, &e.From)
		}
		if len(toJSON) > 0 {
			_ = json.Unmarshal(toJSON, &e.To)
		}
		out = append(out, e)
	}
	return out
}

// variantFromJSON lê o JSON nativo da variação de acordo com o tipo.
func variantFromJSON(raw []byte) engine.Variant {
	var v engine.Variant
	if len(raw) == 0 {
		return v
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return engine.Variant{}
	}
	return v
}
