# Observabilidade (FLAG-19)

A API expõe métricas Prometheus em `GET /metrics` e o compose sobe Prometheus +
Grafana com datasource e dashboard provisionados — sem clique manual.

```mermaid
flowchart LR
  C[cliente] -->|HTTP| API[api :8080]
  API -->|/metrics 5s| P[Prometheus :9090]
  P --> G[Grafana :3001]
  G --> D[Dashboard flagforge]
  API -->|OTLP 4318| J[Jaeger :16686]
  DB[(Postgres)] --- API
```

## Subir

```bash
docker compose -p ff --profile obs up -d --build
```

- API: <http://localhost:8080>
- Prometheus: <http://localhost:9090>
- Grafana: <http://localhost:3001> — `admin` / `admin`, ou anônimo como viewer
- Dashboard: **flagforge** (uid `flagforge`), provisionado em
  `deploy/observability/grafana/provisioning/dashboards/flagforge.json`

O seed roda junto, então já há flag para avaliar.

Sem Grafana, o mesmo dado sai por PromQL:

```bash
curl -sG http://localhost:9090/api/v1/query \
  --data-urlencode 'query=sum by (route) (rate(flagforge_http_requests_total[1m]))'
```

## Métricas expostas

| Métrica | Tipo | Labels | Para quê |
|---|---|---|---|
| `flagforge_http_requests_total` | counter | `route`, `method`, `status` | tráfego e taxa de erro por rota |
| `flagforge_http_request_duration_seconds` | histogram | `route` | latência (p50/p95/p99) |
| `flagforge_cache_requests_total` | counter | `result` (`hit`/`miss`) | eficácia do cache (FLAG-14) |

### Cardinalidade

`route` é **normalizado**, nunca o path cru: `healthz`, `schema`, `revision`,
`audit`, `flags`, `flag`, `variation`, `metrics`, `other`. Usar o path cru
criaria uma série por projeto e por flag — o jeito clássico de derrubar o
Prometheus. A tabela está travada em `TestRouteLabel`.

## Painéis do dashboard

| Painel | Query |
|---|---|
| Requisições/s por rota | `sum by (route) (rate(flagforge_http_requests_total[1m]))` |
| Latência p95 por rota | `histogram_quantile(0.95, sum by (le, route) (rate(flagforge_http_request_duration_seconds_bucket[5m])))` |
| Erros por rota (4xx/5xx) | `sum by (route, status) (rate(flagforge_http_requests_total{status=~"4..|5.."}[1m]))` |
| Cache hit ratio | `sum(rate(flagforge_cache_requests_total{result="hit"}[5m])) / clamp_min(sum(rate(flagforge_cache_requests_total[5m])), 0.000001)` |
| Requisições (5m) | `sum(increase(flagforge_http_requests_total[5m]))` |

## Evidência de carga real (2026-12-13)

Rajada de ~360 requests em 10 s (~250 avaliações de flag, 50 leituras de flag,
36 requests com chave errada, 23 rotas inexistentes), lida do Prometheus:

| Métrica | Valor |
|---|---|
| `variation` | 5,01 req/s |
| `flag` | 0,99 req/s |
| `flags` | 0,72 req/s (401) |
| `other` | 0,44 req/s (401) |
| p95 `variation` | 4,75 ms |
| p95 `flags` | 7,33 ms |
| cache hit ratio | **99,5%** |
| total na janela de 5 min | 383 requests |

O Grafana (dashboard provisionado) respondeu à mesma query via datasource:
`sum(increase(flagforge_http_requests_total[5m]))` → **329,7**.

## Tracing (FLAG-20)

Spans OTLP/HTTP com propagação **W3C** (`traceparent`). Desligado por padrão.

```bash
FLAGFORGE_OTEL_ENDPOINT=http://jaeger:4318 docker compose -p ff --profile obs up -d --build
# Jaeger: http://localhost:16686
```

| Variável | Efeito |
|---|---|
| `FLAGFORGE_OTEL_ENDPOINT` | endpoint OTLP/HTTP (ex.: `http://jaeger:4318`); vazio = desligado |
| `FLAGFORGE_OTEL_SAMPLE` | razão de amostragem 0..1 (default 1) |

Spans: `flagforge.http` (servidor, via `otelhttp`) → `flagforge.evaluate`
(atributos `project`, `flag`, `enabled`, `variation`) ou `flagforge.write`
(`operation`, `project`, `flag`, `http.status_code`).

O `trace_id` do span exportado é o do header `traceparent` do cliente — é assim
que se correlaciona uma avaliação lenta com a requisição de origem.

Cliente de teste:

```bash
curl -s localhost:8080/v1/projects/seed/flags/pricing-limit/variation?user=alice \
  -H "Authorization: Bearer sk_dev_admin_0123456789abcdef" \
  -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
# Jaeger → http://localhost:16686/trace/4bf92f3577b34da6a3ce929d0e0e4736
```

## Decisões

- **`/metrics` é público**, como `/healthz`: é rota de scrape, não de dados.
  As séries são agregadas — nenhum nome de projeto/flag aparece nelas. Em
  ambiente fechado, a recomendação é bloquear por firewall (Vercel Firewall) ou
  trocar para scrape autenticado; isso é infra, não código.
- **Registry por servidor**, não o default do processo: dois `NewServer` no
  mesmo teste não colidem e o pacote não tem estado global.
- **Cache avisa o servidor por callback** (`Cache.OnGet`), então o pacote
  `internal/cache` continua sem importar Prometheus.
- **Prometheus `v2.54.1` e Grafana `11.2.0`** fixados: provisionamento muda
  entre majors.

## Trade-offs

- Métricas são **por instância**. Com múltiplas instâncias (Vercel escala, e o
  container é stateless) cada uma tem seus contadores; o correto é somar
  `sum by (route)` no Prometheus — que é o que os painéis fazem.
- `route="other"` agrupa 404 e rotas desconhecidas; se virar ruído, separar em
  `not_found`.
- O histograma usa buckets padrão do Prometheus (5 ms … 10 s). Se a latência
  cair para microssegundos, os buckets precisam ser reajustados.
