package httpapi

import (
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

// Migrate aplica as migrações embutidas em ordem de nome, de forma idempotente.
func Migrate(db *sql.DB) error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := db.Exec(string(raw)); err != nil {
			return fmt.Errorf("migração %s: %w", name, err)
		}
	}
	return nil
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
