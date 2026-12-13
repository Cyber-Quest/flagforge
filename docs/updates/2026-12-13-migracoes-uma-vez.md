# Atualização — Migrações aplicadas uma vez (bug FLAG-33)

- **Card:** FLAG-33 — BUG — Migrate reexecuta DDL a cada boot e gera erro de PostgREST no Supabase
- **Data:** 2026-12-13
- **Branch:** `fix/flag-33-migracoes-uma-vez`
- **PR:** (preencher ao abrir)
- **Autor:** Wesley Campana

## Contexto

Logs do Supabase (PostgREST) a cada deploy:

```
13 Dec 26 14:14:28  3F000  schema "pg_pgrst_no_exposed_schemas" does not exist
13 Dec 26 13:47:43  3F000  schema "pg_pgrst_no_exposed_schemas" does not exist
```

O serviço **não foi afetado**: `/healthz` 200 e `variation=100` verificados depois
das ocorrências. Mas era ruído de verdade: um erro por deploy.

## Causa

Duas coisas somadas:

1. `httpapi.Migrate` reexecutava **todos** os arquivos de migração em cada boot.
   O SQL tem `IF NOT EXISTS`, mas ainda são comandos DDL.
2. No deploy stateless cada container novo faz boot → DDL. O PostgREST do
   Supabase vê a mudança de schema, tenta recarregar o schema cache e falha
   porque a **Data API está desligada** (decisão do deploy: o flagforge fala
   Postgres direto com pgx, não PostgREST) e nenhum schema está exposto.

## Decisão

Tabela de controle `schema_migrations` e aplicação só do que falta:

```
CREATE TABLE IF NOT EXISTS schema_migrations (
    name       TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)
```

Cada migração roda em **transação** junto com o registro (DDL + insert commitam
juntos). `pg_advisory_lock` numa **conexão dedicada** serializa a aplicação entre
instâncias que subirem ao mesmo tempo (no Vercel, várias podem iniciar juntas).
Conexão dedicada importa: advisory lock é de sessão, e `db.Exec` pelo pool pode
cair em conexões diferentes.

Alternativas descartadas:

- **só confiar no `IF NOT EXISTS`** (estado atual): resolve idempotência, não o
  DDL repetido — era exatamente a origem do evento que disparava o PostgREST.
- **ferramenta externa (golang-migrate, Flyway)**: uma dependência e um passo de
  deploy novo para algo que o embed já resolve em ~40 linhas.
- **checar `information_schema` por tabela**: frágil com múltiplas tabelas por
  arquivo e sem histórico de qual versão rodou.

## Diagrama

```mermaid
sequenceDiagram
  participant C as container novo (deploy)
  participant D as Postgres
  participant P as PostgREST (Supabase)
  C->>D: pg_advisory_lock(flagforge)
  C->>D: SELECT name FROM schema_migrations
  alt migração já aplicada
    D-->>C: nome presente
    Note over C: nada de DDL — boot só consulta
  else migração nova
    C->>D: BEGIN; <sql>; INSERT schema_migrations; COMMIT
    D-->>P: evento de mudança de schema
    Note over P: reload (esperado só quando há migração nova)
  end
  C->>D: pg_advisory_unlock
```

## Mudanças

- `internal/httpapi/postgres.go`: `Migrate` delega para `migrate(db) (int, error)`,
  com `schema_migrations`, advisory lock em conexão dedicada, transação por
  migração e contagem de aplicadas.
- `internal/httpapi/migrate_test.go` (novo): segunda execução aplica **0**; existe
  um registro por arquivo embutido.
- `docs/runbook.md`: linha nova no troubleshooting (ruído de PostgREST → desligar
  Data API no Supabase).

## Trade-offs

- **Migração aplicada não pode ser editada.** Mudou o SQL? Crie um arquivo novo.
  É a regra padrão de migração, agora imposta pelo registro.
- **Chave do advisory lock é global ao banco** (`flagforge`): se outro app usar o
  mesmo Postgres com a mesma chave, serializa junto (não corrompe, só espera).
- O primeiro boot de um banco novo **continua** emitindo DDL (e o PostgREST pode
  logar uma vez). É o comportamento correto: schema nasceu agora.

## Evidências

- Teste local com Postgres real (compose):

```
=== RUN   TestMigrateAppliesOnlyOnce
--- PASS: TestMigrateAppliesOnlyOnce (0.08s)
```

- Suíte completa com `FLAGFORGE_TEST_DSN` apontando para Postgres: 6 pacotes verdes
  com `-race`.
- Produção após o bug: `/healthz` 200 e `variation=100` (sem impacto no serviço).

## Ação de plataforma (operacional)

No Supabase: **Settings → API → desligar a Data API** (ou expor um schema). Com a
Data API desligada, o PostgREST não recarrega mais — e, com este fix, nem haverá
DDL em boot para ele ver.

## Próximos passos

- Observar os logs do Supabase no próximo deploy: esperado zero `3F000`.
