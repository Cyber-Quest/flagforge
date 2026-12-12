# Atualização — docker compose com Postgres e seed

- **Card:** FLAG-15 — E3.3 — docker compose com Postgres e seed
- **Data:** 2026-12-12
- **Branch:** `feat/flag-15-compose-seed`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/12
- **Merge:** fb34ac5 (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

O card pede "um comando sobe tudo e o seed carrega 3 flags". Antes disso, subir
o serviço exigia: criar Postgres, exportar `FLAGFORGE_DATABASE_URL` e
`FLAGFORGE_API_KEYS`, rodar a migração e criar flags à mão com `curl`. Quem
clonasse o repo não tinha um caminho que funcionasse.

## Decisão

`compose.yaml` com quatro serviços e um resultado verificável:

| Serviço | Papel |
|---|---|
| `postgres` | `postgres:16-alpine`, healthcheck `pg_isready` |
| `api` | imagem distroless construída do repo; healthcheck via binário próprio |
| `seed` | one-shot `go run ./scripts/seed.go` contra a API depois do healthy |
| `migrate` | perfil `tools` para rodar a migração isolada |

O seed carrega **3 flags, uma de cada tipo**, exercitando o caminho real (API +
auth + validação + auditoria), não `INSERT` direto:

1. `checkout-v2` — `bool`, rollout 50%
2. `banner-cta` — `string`, rollout 100%, duas variações
3. `pricing-limit` — `number`, com regra `plan=pro` → 100 (default 10)

Detalhes que o compose resolveu:

- **Healthcheck em distroless**: a imagem final não tem shell nem `curl`. Em vez
  de trocar por uma imagem gorda, `cmd/health` é um binário de 2 MB do mesmo
  módulo (`flagforge-health`).
- **DNS do Docker Desktop**: o resolvedor embutido `127.0.0.11` respondia
  intermitentemente ("server misbehaving"), então o compose usa uma rede própria
  (`172.28.0.0/24`) com o Postgres em IP fixo. É um contorno de ambiente local,
  documentado no próprio arquivo — em Kubernetes/Docker Swarm a descoberta é
  outra.

Alternativas descartadas:

- **seed com `psql` direto no banco**: pularia auth, validação e auditoria —
  justamente o que o E2 construiu. O seed via API prova os dois.
- **`depends_on` sem `condition: service_healthy`**: o seed subia antes da API
  aceitar conexão (foi o primeiro erro real).
- **imagem `alpine` para o healthcheck**: mantém shell no caminho; o binário
  próprio é menor e não abre superfície.

## Diagrama

```mermaid
flowchart LR
  P[(postgres)] -->|healthy| A[api]
  A -->|healthy| S[seed one-shot]
  S -->|POST /v1/projects/seed/flags| A
  S -->|GET ?variation segment=plan:pro| A
  A -->|SELECT/INSERT| P
  U[desenvolvedor] -->|docker compose up --build| P
  U --> A
```

## Mudanças

- `compose.yaml` (novo): postgres, api, seed, migrate (perfil `tools`), rede e
  volumes.
- `Dockerfile` (novo): multi-stage → distroless, `CGO_ENABLED=0`, dois binários.
- `cmd/health/main.go` (novo): healthcheck sem shell.
- `scripts/seed.go` (novo): 3 flags via API + avaliação de segmento.
- `internal/httpapi/compose_test.go` (novo): trava compose/seed/Dockerfile no CI
  (serviços, seed com 3 flags e os 3 kinds, binário de health).

## Trade-offs

- **`go run` no seed** baixa módulos na primeira execução (volume `gomod`
  mitiga). Um binário pré-compilado no Dockerfile seria mais rápido, mas acopla
  o seed ao build da API.
- **IP fixo** no Postgres funciona localmente; em outra máquina o compose cria a
  rede igualmente, mas é uma solução de dev, não de produção.
- **Senha `ff_dev` no compose**: óbvio para dev e sem segredo real; produção usa
  env/secrets (FLAG-23).

## Evidências

Execução real do stack (`docker compose -p ff up -d --build`):

```
Container ff-postgres-1 Healthy
Container ff-api-1 Healthy
Container ff-seed-1 Started

seed: criada  seed/checkout-v2
seed: criada  seed/banner-cta
seed: criada  seed/pricing-limit
seed: avaliação pricing-limit(plan=pro): {"enabled":true,"key":"pricing-limit","variation":100}
seed ok
```

Banco depois do seed:

```
 project |      key      |  kind  | rollout
---------+---------------+--------+---------
 seed    | banner-cta    | string |     100
 seed    | checkout-v2   | bool   |      50
 seed    | pricing-limit | number |     100
```

Auditoria (3 creates com ator `admin`) e `GET /v1/revision` →
`{"revision":"2o0o3l3zcjx0j"}`.

Testes: `go test -race ./internal/httpapi -run 'TestCompose|TestSeed|TestDockerfile'`
→ 3/3.

## Próximos passos

- FLAG-16 (E3.4): o SDK Go sobe contra este compose.
- FLAG-21 (E4.3): o mesmo Dockerfile é a base do deploy público.
