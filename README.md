# flagforge

Feature flags com **semântica explícita**: cada decisão de borda é um teste, não uma
suposição. Ligue e desligue comportamento em produção **sem deploy**, com histórico
de quem mudou e avaliação determinística.

**Demo no ar:** <https://flagforge-theta.vercel.app> — `GET /healthz` → `{"status":"ok"}`

## Para que serve

| Problema real | O que o flagforge faz |
|---|---|
| Feature nova quebrou e você precisa desligar **agora** | **Kill switch**: `PATCH {"enabled":false}`. O efeito é imediato na avaliação, sem build e sem deploy. |
| Liberar para 10% dos usuários e ir aumentando | **Rollout por porcentagem** determinístico (hash FNV‑1a). O mesmo usuário sempre cai no mesmo lado, em qualquer instância. |
| Cliente do plano `pro` vê preço diferente | **Regras por segmento** com precedência explícita (a primeira que casa vence). |
| "Quem ligou essa flag e quando?" | **Auditoria append-only**: toda escrita registra ator, versão e timestamp. |
| A API de flags caiu, e agora? | **SDKs com fallback**: respondem com o último snapshot conhecido; se nunca houve snapshot, erro explícito (nunca `false` silencioso). |
| Flag ligada sem querer para usuário anônimo | **Borda explícita**: rollout parcial + usuário vazio = desligado (decisão documentada e testada). |

## Como funciona

```mermaid
flowchart LR
  APP[aplicação] -->|"Bool/String/Number"| SDK[SDK Go ou TS]
  SDK -->|"GET /variation?user=&segment="| API[API :8080]
  API --> C{cache TTL 30s}
  C -->|hit| E[avaliador puro<br/>~31 ns · 0 allocs]
  C -->|miss| DB[(Postgres)]
  DB --> E
  E --> R[variação tipada + enabled]
  SDK -->|"polling /v1/revision"| API
  API --> MET[/metrics Prometheus/]
  API --> OTEL[OTLP traces]
```

Três camadas:

1. **Avaliador puro** (`internal/engine`): kill switch, rollout, segmentos e
   variações tipadas. Sem I/O no caminho quente — ~31 ns por avaliação, 0 alocações.
2. **API + persistência**: CRUD validado, API key em tempo constante, rate limit,
   auditoria e Postgres com migrações no boot. Cache local com TTL e
   `/v1/revision` para o cliente saber se o snapshot envelheceu.
3. **SDKs** (`sdk/go`, `sdk/ts`): mesma semântica de fallback e polling nos dois.

## Como usar na sua aplicação

### 1. Suba o serviço

```bash
docker compose up --build
```

Isso sobe Postgres + API em `http://localhost:8080` e carrega 3 flags de demonstração.
Para avaliar uma delas:

```bash
curl -s "http://localhost:8080/v1/projects/seed/flags/pricing-limit/variation?user=alice&segment=plan%3Apro" \
  -H "Authorization: Bearer sk_dev_admin_0123456789abcdef"
# {"enabled":true,"key":"pricing-limit","variation":100}
```

> O `segment` vai **percent-encoded** (`plan%3Apro`). Query crua (`plan:pro`) também
> funciona, mas proxies podem re-codificar `:` — o servidor decodifica de qualquer forma.

### 2. Go

```go
import (
    "context"
    "time"

    flagsdk "github.com/Cyber-Quest/flagforge/sdk/go"
)

client := flagsdk.New(flagsdk.Config{
    BaseURL:      "http://localhost:8080",
    Project:      "seed",
    APIKey:       os.Getenv("FLAGFORGE_KEY"), // escopo "read" já basta
    PollInterval: 30 * time.Second,           // 0 = sem polling
})
client.Start(context.Background())
defer client.Stop()

on, err := client.Bool(ctx, "checkout-v2", flagsdk.Context{
    UserID:   user.ID,
    Segments: map[string]string{"plan": user.Plan},
})
if err != nil {
    // servidor fora e sem snapshot: decida o fallback da SUA aplicação
    on = false
}
if on {
    // novo checkout
}
```

`String` e `Number` seguem o mesmo padrão. Com o servidor fora, o cliente devolve a
última variação conhecida **sem erro**; sem snapshot, devolve erro explícito.

### 3. TypeScript / JavaScript

```ts
import { FlagForge } from '@flagforge/sdk';

const ff = new FlagForge({
  baseURL: 'http://localhost:8080',
  project: 'seed',
  apiKey: process.env.FLAGFORGE_KEY!,
  pollIntervalMs: 30_000,
});
ff.start();

const on = await ff.bool('checkout-v2', { userId: user.id, segments: { plan: user.plan } });
const texto = await ff.string('banner-cta', { userId: user.id });
const limite = await ff.number('pricing-limit', { userId: user.id, segments: { plan: user.plan } });
```

O SDK TS é ESM puro, **sem dependências** (`fetch` nativo) e tem o mesmo contrato do
Go — a paridade é testada no CI comparando os dois.

### 4. Qualquer linguagem (HTTP puro)

```bash
KEY=sk_dev_admin_0123456789abcdef
BASE=http://localhost:8080

# criar flag
curl -s -X POST "$BASE/v1/projects/meuapp/flags" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"key":"checkout-v2","kind":"bool","enabled":true,"rollout":50}'

# avaliar
curl -s "$BASE/v1/projects/meuapp/flags/checkout-v2/variation?user=alice" \
  -H "Authorization: Bearer $KEY"

# desligar (kill switch) — ifVersion evita sobrescrever mudança alheia
curl -s -X PATCH "$BASE/v1/projects/meuapp/flags/checkout-v2" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"enabled":false,"ifVersion":1}'

# quem mudou o quê
curl -s "$BASE/v1/audit?project=meuapp&limit=20" -H "Authorization: Bearer $KEY"
```

### 5. Migrando de `if`/env var para flag

```diff
- if os.Getenv("CHECKOUT_V2") == "true" {
+ if client.Bool(ctx, "checkout-v2", flagsdk.Context{UserID: user.ID}) {
      novoCheckout()
  }
```

Regra prática: crie a flag **desligada**, valide a avaliação com dois contextos,
só então ligue. O primeiro teste é a avaliação, não o comportamento.

## API

| Método | Rota | Escopo | O que faz |
|---|---|---|---|
| `GET` | `/healthz` | público | healthcheck |
| `GET` | `/v1/schema` | público | contrato público resumido |
| `GET` | `/metrics` | público | métricas Prometheus |
| `GET` | `/v1/revision` | read | revision do cache (polling do SDK) |
| `GET` | `/v1/audit?project=&key=&limit=` | read | trilha de auditoria |
| `GET` | `/v1/projects/{p}/flags/{k}` | read | registro da flag |
| `POST` | `/v1/projects/{p}/flags` | write | cria flag (`201`; `409` se existe) |
| `PATCH` | `/v1/projects/{p}/flags/{k}` | write | edita; exige `ifVersion` |
| `GET` | `/v1/projects/{p}/flags/{k}/variation` | read | **avalia** (`user=`, `segment=`) |

Autenticação: `Authorization: Bearer <chave>`, com keyring no formato
`label:escopos:chave;outra:read:chave2` (escopos: `read`, `write`, `*`).

**Documentação interativa:** <https://flagforge-theta.vercel.app/docs> (Swagger UI
com exemplos de request e "Try it out") · spec cru:
<https://flagforge-theta.vercel.app/openapi.yaml> · fonte em
[`docs/openapi.yaml`](docs/openapi.yaml).

## Rodar localmente

```bash
go test ./...                              # suíte completa
go test -bench=. -benchmem ./internal/engine
go run ./cmd/server                        # ou: docker compose up --build
```

Variáveis de ambiente do servidor:

| Variável | Default | Para quê |
|---|---|---|
| `PORT` | `8080` | porta HTTP |
| `FLAGFORGE_API_KEYS` | — (obrigatória) | keyring das chaves |
| `FLAGFORGE_DATABASE_URL` | — | Postgres; sem ela, repositório em memória |
| `FLAGFORGE_RATE` / `FLAGFORGE_BURST` | `60` / `120` | token bucket por chave |
| `FLAGFORGE_CACHE_TTL` | `30s` | validade do cache local |
| `FLAGFORGE_DB_MAX_CONNS` | `5` | pool por instância |
| `FLAGFORGE_OTEL_ENDPOINT` | — | tracing OTLP (desligado se vazio) |
| `FLAGFORGE_OTEL_SAMPLE` | `1` | razão de amostragem |

## Deploy

**No ar:** <https://flagforge-theta.vercel.app> — Vercel (imagem via
`Dockerfile.vercel`, preset Container) + Supabase (Postgres free, Session pooler IPv4).
Passo a passo, variáveis e limitações em [`docs/deploy.md`](docs/deploy.md).

O CI tem um job `image` que constrói essa imagem, sobe o container e exige
`/healthz` = 200 em cada PR.

## Observabilidade

`/metrics` expõe tráfego, latência e cache hit por rota; o tracing sai por OTLP com
propagação W3C (`traceparent`). A stack local sobe com:

```bash
docker compose -p ff --profile obs up -d --build
# Prometheus :9090 · Grafana :3001 (dashboard provisionado) · Jaeger :16686
```

Detalhes, queries e painéis em [`docs/observability.md`](docs/observability.md).

## Números

Avaliação (benchmark, container Linux/amd64):

| Benchmark | Tempo | Alocações |
|---|---|---|
| `BenchmarkEvaluate` (rollout 50%) | **31,1 ns/op** | **0** |
| `BenchmarkEvaluateWithSegments` (2 regras) | **119,6 ns/op** | **0** |

Carga (k6, 200 rps constantes por 30 s, com regra de segmento):

| Métrica | Valor |
|---|---|
| Taxa | **200 rps** (6.002 requisições) |
| p50 / p95 / p99 | 354 µs / 577 µs / 1,16 ms |
| falhas | **0%** |

Como reproduzir: [`loadtest/README.md`](loadtest/README.md).

## Estrutura

```
cmd/server/           # ponto de entrada HTTP
internal/engine/      # avaliador puro (kill switch, rollout, segmentos, variações)
internal/httpapi/     # rotas, auth, rate limit, auditoria, cache, métricas, tracing
internal/cache/       # snapshot com TTL e revision
internal/telemetry/   # setup OTLP
sdk/go, sdk/ts/       # clientes com fallback de snapshot
deploy/observability/ # Prometheus + Grafana provisionados
loadtest/             # k6 a 200 rps
docs/updates/         # uma doc por atualização, com diagrama Mermaid
docs/deploy.md        # deploy público (Vercel + Supabase)
docs/observability.md # métricas, dashboard e como subir a stack
docs/runbook.md       # rotação de chave, rollback e incidente de flag
docs/e5/              # linha de base e material do design partner
```

## Documentação

- [Deploy](docs/deploy.md) · [Observabilidade](docs/observability.md) · [Runbook](docs/runbook.md)
- [Semântica de borda](docs/updates/2026-12-12-semantica-de-borda.md) — as decisões que o avaliador toma
- [Índice de atualizações](docs/updates/README.md) — o porquê de cada mudança

## Fluxo de trabalho

Branch por card (`feat/<CARD>-slug`), teste antes do código, doc em `docs/updates/`,
PR por card e bug sempre com card próprio. Ver `docs/updates/README.md`.
