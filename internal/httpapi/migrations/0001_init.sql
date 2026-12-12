-- 0001_init: flags por projeto e trilha de auditoria append-only.
--
-- Decisões de schema:
--   * (project, key) é a identidade da flag; a versão é o controle otimista
--     do PATCH (FLAG-7) e nunca é rebaixada.
--   * variations e segments ficam em JSONB: segmentos são uma LISTA ordenada
--     (a ordem é a precedência do FLAG-4), e JSONB preserva a ordem do array.
--   * audit_log não tem updated_at nem deleted_at: é append-only por schema.

CREATE TABLE IF NOT EXISTS project_flags (
    project     TEXT        NOT NULL,
    key         TEXT        NOT NULL,
    enabled     BOOLEAN     NOT NULL DEFAULT FALSE,
    rollout     INTEGER     NOT NULL DEFAULT 0,
    kind        TEXT        NOT NULL DEFAULT 'bool',
    default_value JSONB     NOT NULL DEFAULT 'false'::jsonb,
    variations  JSONB       NOT NULL DEFAULT '[]'::jsonb,
    segments    JSONB       NOT NULL DEFAULT '[]'::jsonb,
    version     INTEGER     NOT NULL DEFAULT 1,
    updated_by  TEXT        NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project, key),
    CONSTRAINT project_flags_rollout_range CHECK (rollout BETWEEN 0 AND 100),
    CONSTRAINT project_flags_version_positive CHECK (version > 0),
    CONSTRAINT project_flags_kind_valid CHECK (kind IN ('bool', 'string', 'number')),
    CONSTRAINT project_flags_key_format CHECK (key ~ '^[a-z0-9][a-z0-9_.-]{0,62}$')
);

CREATE INDEX IF NOT EXISTS project_flags_project_idx ON project_flags (project, key);

CREATE TABLE IF NOT EXISTS audit_log (
    id         BIGSERIAL   PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor      TEXT        NOT NULL,
    action     TEXT        NOT NULL,
    project    TEXT        NOT NULL,
    key        TEXT        NOT NULL,
    from_value JSONB,
    to_value   JSONB,
    CONSTRAINT audit_log_action_valid CHECK (action IN ('create', 'update'))
);

CREATE INDEX IF NOT EXISTS audit_log_project_idx ON audit_log (project, key, at DESC);

-- Garantia de append-only no nível do banco: bloqueia UPDATE e DELETE.
CREATE OR REPLACE FUNCTION audit_log_no_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_log é append-only: % bloqueado', TG_OP;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS audit_log_append_only ON audit_log;
CREATE TRIGGER audit_log_append_only
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_no_mutation();
