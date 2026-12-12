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

## Uso

```bash
go test ./...
go test -bench=. -benchmem ./internal/engine
go run ./cmd/server       # GET /healthz em :8080 (ou $PORT)
```

## Estrutura

```
cmd/server/          # ponto de entrada HTTP
internal/engine/     # avaliador de flags (domínio)
.github/workflows/   # CI mínimo: vet, build, test -race
docs/updates/        # uma doc por atualização, com diagrama Mermaid
```

## Fluxo de trabalho

Branch por card (`feat/<CARD>-slug`), teste antes do código, doc em `docs/updates/`,
PR por card. Ver `docs/updates/README.md`.


