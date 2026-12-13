# flagforge

Feature flags com semântica de avaliação explícita: cada decisão de borda é um teste,
não uma suposição.

## Estado

Fase E1 (avaliação confiável) concluída: semântica de borda, variações tipadas e
regras por segmento, todas cobertas por teste de tabela. O avaliador é puro — sem
I/O no caminho quente.

## Desempenho da avaliação

Medido com `go test -bench=. -benchmem -count=3 ./internal/engine` (Linux/amd64,
container `golang:1.27`, Intel i3-9350KF):

| Benchmark | Tempo por avaliação | Bytes/op | Alocações |
|---|---|---|---|
| `BenchmarkEvaluate` (flag sem segmentos, rollout 50%) | **31,1 ns/op** | 0 B | **0** |
| `BenchmarkEvaluateWithSegments` (2 regras de segmento) | **119,6 ns/op** | 0 B | **0** |

`TestEvaluateZeroAlloc` trava o orçamento: qualquer alocação no caminho quente
reprova a suíte.

## Carga (k6)

Medido com [`loadtest/k6.js`](loadtest/k6.js): **200 rps** constantes por 30 s no
caminho de avaliação, com regra de segmento. Números reais, não estimativa —
k6, API e Postgres na mesma máquina (Intel i3-9350KF, 4 vCPU, Docker Desktop):

| Métrica | Valor |
|---|---|
| Taxa | **200 rps** (6.002 requisições em 30 s) |
| p50 | 354 µs |
| p95 | 577 µs |
| p99 | 1,16 ms |
| falhas | **0%** |

Thresholds no próprio script (`p95 < 100 ms`, `p99 < 200 ms`, falha < 1%). Como
reproduzir em [`loadtest/README.md`](loadtest/README.md).

## Uso

```bash
go test ./...
go test -bench=. -benchmem ./internal/engine
go run ./cmd/server       # GET /healthz em :8080 (ou $PORT)
```

## Deploy

**No ar:** <https://flagforge-theta.vercel.app> — `GET /healthz` responde
`{"status":"ok"}`.

`ash
curl -s https://flagforge-theta.vercel.app/healthz
curl -s "https://flagforge-theta.vercel.app/v1/projects/demo/flags/pricing-limit/variation?user=alice&segment=plan%3Apro" \
  -H "Authorization: Bearer <chave>"
# {"enabled":true,"key":"pricing-limit","variation":100}
`

Público, sem cartão: **Vercel** (imagem via `Dockerfile.vercel`, preset
Container) + **Supabase** (Postgres free, Session pooler IPv4). Passo a passo,
variáveis de ambiente e limitações em [`docs/deploy.md`](docs/deploy.md).

O CI tem um job `image` que constrói essa imagem, sobe o container e exige
`/healthz` = 200 em cada PR.

## Estrutura

```
cmd/server/          # ponto de entrada HTTP
internal/engine/     # avaliador de flags (domínio)
sdk/go, sdk/ts/      # clientes com fallback de snapshot
.github/workflows/   # CI: vet, build, test -race, OpenAPI, SDK TS, imagem de deploy
deploy/observability/ # Prometheus + Grafana provisionados (FLAG-19)
docs/updates/        # uma doc por atualização, com diagrama Mermaid
docs/deploy.md       # deploy público (Vercel + Supabase)
docs/observability.md # métricas, dashboard e como subir a stack
docs/runbook.md      # rotação de chave, rollback e incidente de flag
docs/e5/             # linha de base, kit de design partner, plano de migração e template do case
```

## Fluxo de trabalho

Branch por card (`feat/<CARD>-slug`), teste antes do código, doc em `docs/updates/`,
PR por card. Ver `docs/updates/README.md`.


