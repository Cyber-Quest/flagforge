# Atualização — Repositório Postgres com migração

- **Card:** FLAG-13 — E3.1 — Repositório Postgres
- **Data:** 2026-12-12
- **Branch:** `feat/flag-13-postgres`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/10
- **Merge:** 8760b6f (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Tudo vivia em memória: reiniciar o processo perdia as flags e a trilha de
auditoria. O card exige `internal/store/postgres.go` + migrações, mantendo o
**contrato do Store** que o CRUD (FLAG-7), a auditoria (FLAG-9) e o rate limit
(FLAG-10) já consumiam.

## Decisão

`PostgresRepo` implementa a interface `Repo` existente e `PostgresAudit` a
interface `Auditor` — trocar de memória para banco não toca uma linha do
servidor. A escolha é por ambiente: `FLAGFORGE_DATABASE_URL` presente usa
Postgres; ausente cai no `MemRepo` e avisa no log.

Decisões de schema (em `internal/httpapi/migrations/0001_init.sql`):

| Decisão | Motivo |
|---|---|
| PK `(project, key)` | a identidade da flag é o par; `key` sozinha colidiria entre projetos |
| `variations`/`segments` em **JSONB array** | segmentos são lista **ordenada** — a ordem é a precedência (FLAG-4); JSONB preserva ordem de array |
| `version` com `CHECK (version > 0)` | a versão é o controle otimista do 409; versão zero seria bug silencioso |
| `rollout` com `CHECK BETWEEN 0 AND 100` | a validação do app existe, mas a constraint é a última linha |
| `key` com `CHECK` de regex | mesma regra do `keyPattern` do servidor |
| `audit_log` **sem** `updated_at` | não há o que atualizar: append-only |
| trigger `BEFORE UPDATE OR DELETE` | append-only garantido **no banco**, não só na API |

Alternativas descartadas:

- **normalizar variações/segmentos em tabelas filhas**: mais "SQL puro", mas
  obrigaria a manter a ordem com `position` e 3 joins por leitura — sem ganho
  para uma lista curta que só é lida inteira.
- **`database/sql` puro sem driver específico**: `pgx` via `stdlib` dá o mesmo
  `*sql.DB` com pool melhor e tipos JSONB nativos.
- **migrações externas (goose/migrate)**: uma dependência e um binário a mais
  para duas tabelas; `embed` + `IF NOT EXISTS` resolve e é idempotente.

## Diagrama

```mermaid
erDiagram
  PROJECT_FLAGS {
    text project PK
    text key PK
    bool enabled
    int rollout
    text kind
    jsonb default_value
    jsonb variations
    jsonb segments
    int version
    text updated_by
    timestamptz updated_at
  }
  AUDIT_LOG {
    bigserial id PK
    timestamptz at
    text actor
    text action
    text project
    text key
    jsonb from_value
    jsonb to_value
  }
```

```mermaid
flowchart LR
  A[cmd/server] --> B{FLAGFORGE_DATABASE_URL?}
  B -->|sim| C[PostgresRepo + PostgresAudit]
  C --> D[Migrate: 0001_init.sql]
  B -->|não| E[MemRepo + MemAudit]
  C --> F[Repo / Auditor interfaces]
  E --> F
```

## Mudanças

- `internal/httpapi/migrations/0001_init.sql` (novo): tabelas, constraints e
  trigger append-only.
- `internal/httpapi/postgres.go` (novo): `Migrate`, `PostgresRepo`,
  `PostgresAudit`, round-trip de `Variant`/`SegmentRule`.
- `internal/httpapi/postgres_test.go` (novo): 5 testes de contrato contra banco
  real, pulados sem `FLAGFORGE_TEST_DSN`.
- `cmd/server/main.go` + `cmd/server/config.go`: escolha de repositório por env e
  rate limit configurável (`FLAGFORGE_RATE`, `FLAGFORGE_BURST`).
- `.github/workflows/ci.yml`: service container `postgres:16-alpine` e
  `FLAGFORGE_TEST_DSN` no job de teste.
- `go.mod`: `github.com/jackc/pgx/v5` (única dependência nova, justificada).

## Trade-offs

- **`Migrate` sem tabela de versão**: idempotente hoje (tudo `IF NOT EXISTS`),
  mas migrações destrutivas futuras precisarão de controle de versão. Dívida
  registrada.
- **Sem pool tuning**: `sql.Open` com defaults; o load test (FLAG-22) vai dizer
  se é insuficiente.
- **`Put` não checa versão no banco**: o 409 é decidido na camada HTTP. Dois
  processos concorrentes ainda podem se sobrescrever entre `Get` e `Put` — o
  `SELECT ... FOR UPDATE` / `WHERE version = $n` fica como dívida para quando
  houver mais de uma réplica (E4).

## Evidências

- Testes contra o Postgres **real** (container `flagforge-pg`, porta 55432):

```
--- PASS: TestPostgresRepoContract
--- PASS: TestPostgresRepoPreservesSegmentsAndVariants
--- PASS: TestMigrateIsIdempotent
--- PASS: TestPostgresAuditAppendOnly
--- PASS: TestSchemaHasVersionGuard
ok  github.com/Cyber-Quest/flagforge/internal/httpapi  0.494s
```

- O teste de append-only prova o trigger: `UPDATE audit_log` e `DELETE FROM
  audit_log` falharam como esperado.
- `go vet`, `go build`, `gofmt -l` limpos; `go test -race ./...` verde nos 4
  pacotes + `cmd/server`.

## Próximos passos

- FLAG-14 (E3.2): cache local com TTL e endpoint de `revision` — a query por
  request deixa de existir.
- FLAG-15 (E3.3): `compose.yaml` com este Postgres e seed de 3 flags.
