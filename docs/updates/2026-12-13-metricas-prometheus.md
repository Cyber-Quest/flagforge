# Atualização — Métricas Prometheus e dashboard com tráfego real

- **Card:** FLAG-19 — E4.1 — Métricas Prometheus (latência, cache hit, erro por rota)
- **Data:** 2026-12-13
- **Branch:** `feat/flag-19-metricas-prometheus`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/19
- **Merge:** 5cc7904 (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

O card pede `/metrics` + dashboard JSON, com DoD "dashboard mostra tráfego real
de carga". Até aqui o serviço só tinha `/healthz`: qualquer degradação de
latência, taxa de erro ou cache passaria despercebida.

## Decisão

`prometheus/client_golang` (v1.20.5 — a v1.25 exige Go 1.26 e o `Dockerfile`
fixa Go 1.25) com **registry por servidor**, e os três sinais que respondem
"está funcionando?":

| Sinal | Métrica | Por quê |
|---|---|---|
| tráfego e erro | `flagforge_http_requests_total{route,method,status}` | acha rota quebrada e 401 em massa |
| latência | `flagforge_http_request_duration_seconds{route}` | p95 por rota; `/metrics` é histograma |
| cache | `flagforge_cache_requests_total{result}` | prova que o cache do FLAG-14 está valendo |

O rótulo `route` é **normalizado** (`variation`, `flags`, `flag`, …). Path cru
seria uma série por projeto/flag — explosão de cardinalidade.

Ponto de instrumentação **único**: `handleFull` mede tempo e status depois de
`handleCore`, então 401/403/429 também entram nas métricas (são justamente os
erros que importam). `/metrics` é servido antes do pipeline, como `/healthz`.

O cache avisa por callback (`Cache.OnGet`), então `internal/cache` não importa
Prometheus e continua testável sem o pacote de métricas.

Dashboard: Grafana provisionado por arquivo (datasource + dashboard), dentro do
compose no profile `obs` — `docker compose --profile obs up -d` e o dashboard
aparece pronto, sem importar JSON à mão.

Alternativas descartadas:

- **exposição escrita à mão (sem dependência)**: economiza ~10 módulos indiretos,
  mas histograms e encoding de texto do Prometheus são fáceis de errar de um
  jeito que só aparece no scrape;
- **registry default do processo**: dois servidores no mesmo teste dão panic de
  registro duplicado;
- **métricas na borda (Vercel/middleware externo)**: mediria o proxy, não a
  aplicação — latência e cache hit são internos.

## Diagrama

```mermaid
sequenceDiagram
  participant C as cliente
  participant H as Handler
  participant Hf as handleFull
  participant Core as handleCore
  participant M as metricsSet
  participant P as Prometheus :9090
  C->>H: GET /v1/projects/p1/flags/x/variation
  H->>Hf: (método, path, auth, body)
  Hf->>Core: pipeline (auth, rate limit, rota)
  Core-->>Hf: status 200
  Hf->>M: observeRequest(route=variation, status=200, 4,7ms)
  Hf-->>C: resposta
  loop a cada 5s
    P->>H: GET /metrics
    H->>M: registry.Gather()
    H-->>P: text/plain (Prometheus)
  end
  P->>P: rate() / histogram_quantile()
  Note over P: dashboard "flagforge" consulta p95, erro e cache hit
```

## Mudanças

- `internal/httpapi/metrics.go` (novo): registry, contadores, histograma,
  `routeLabel`, handler de `/metrics`.
- `internal/httpapi/server.go`: `metrics` no `Server`; `handleFull` vira o ponto
  de observação e `handleCore` fica com o pipeline; `Handler` serve `/metrics`
  antes da autenticação; `Handle` passa a usar `handleFull`.
- `internal/cache/cache.go`: `OnGet(func(hit bool))` para hit/miss.
- `internal/httpapi/cache_handler.go`: `WithCache` liga o observador.
- `deploy/observability/` (novo): `prometheus.yml`, provisioning do Grafana
  (datasource `prometheus` + dashboard `flagforge`).
- `compose.yaml`: serviços `prometheus` (9090) e `grafana` (3001) no profile `obs`.
- `internal/httpapi/metrics_test.go`, `observability_test.go` (novos).
- `docs/observability.md` (novo): como subir, métricas, painéis e evidência.

## Trade-offs

- **`/metrics` público**: é scrape, não dado de negócio; as séries são agregadas.
  Em ambiente fechado, bloquear na borda.
- **Métricas por instância** no deploy stateless: os painéis usam `sum by
  (route)`, então a leitura continua correta.
- **`route="other"`** agrupa 404 e rotas desconhecidas; vira `not_found` se
  incomodar.
- **Buckets padrão** (5 ms–10 s) do histograma: se a latência cair para
  microssegundos, reajustar.
- **Uma dependência nova** (`client_golang` + 10 indiretas) num projeto que
  evitava dependências — o custo de reimplementar o formato Prometheus é maior.

## Evidências

Carga local: ~360 requests em 10 s (250 avaliações, 50 leituras de flag, 36 com
chave errada, 23 de rota inexistente). Lido do Prometheus:

```
sum by (route) (rate(flagforge_http_requests_total[1m]))
  variation 5.01/s · flag 0.99/s · flags 0.72/s · other 0.44/s

histogram_quantile(0.95, ...)
  variation 4.75ms · flag 5.00ms · flags 7.33ms

cache hit ratio                     0.995
sum(increase(flagforge_http_requests_total[5m]))   382.9

erros: flag 404 0.86/s · flags 401 0.62/s · other 401 0.39/s
```

Grafana: dashboard `flagforge` provisionado (uid `flagforge`) e datasource
respondendo a mesma query (`329,7` requests/5m).

## Próximos passos

- FLAG-20 (OpenTelemetry) usa o mesmo ponto de instrumentação para traces.
- FLAG-22 (k6) gera carga sustentada de 200 rps e valida os painéis sob estresse.
