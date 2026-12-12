# Atualização — Benchmark da avaliação com orçamento de alocação

- **Card:** FLAG-5 — E1.4 — Benchmark da avaliação
- **Data:** 2026-12-12
- **Branch:** `feat/flag-5-benchmark`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/4
- **Merge:** ff374fc (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

O épico FLAG-1 promete "provar determinismo com número, não com opinião". Sem
benchmark, qualquer afirmação de que a avaliação é barata é opinião. O card pede
`BenchmarkEvaluate` com **0 alocações no caminho quente** e o número no README,
com antes/depois registrado.

## Decisão

Dois benchmarks e um portão de teste:

1. `BenchmarkEvaluate` — flag sem segmentos, rollout 50%, `ReportAllocs`.
2. `BenchmarkEvaluateWithSegments` — duas regras de segmento (FLAG-4), que é o
   caminho mais caro introduzido no E1.
3. `TestEvaluateZeroAlloc` — `testing.AllocsPerRun` exigindo `0`. Sem esse teste, o
   benchmark vira relatório que ninguém olha.

O avaliador já nasceu sem alocação por design: `bucket` monta o hash **por byte**
(`h.Write` sobre string, sem `[]byte(...)`), e as regras leem mapas existentes.
O "antes" é o stub do esqueleto (não medível: `return false`) — então o registro
honesto é a **linha de base da implementação**, repetida antes e depois para provar
estabilidade, e a meta declarada de 0 B/op.

Alternativas descartadas:

- **`fasthash` manual inline** em vez de `hash/fnv`: não medi porque a
  `hash/fnv` já não aloca; otimizar sem número é opinião.
- **`-benchtime=1s` só**: medi com `-count=3` para ter variância e não registrar
  um pico como média.

## Diagrama

```mermaid
flowchart LR
  A[BenchmarkEvaluate] --> B[go test -bench]
  C[TestEvaluateZeroAlloc] --> D{AllocsPerRun == 0?}
  D -->|não| E[teste vermelho, CI quebra]
  D -->|sim| F[CI verde + número no README]
  B --> F
```

## Mudanças

- `internal/engine/bench_test.go` (novo): 2 benchmarks + portão de 0 alocações.
- `README.md`: seção "Desempenho da avaliação" com a tabela e a máquina de medição.

## Trade-offs

- **Número é Linux, não Windows**: esta máquina tem o Smart App Control bloqueando
  binários Go no host; a medição roda no container `golang:1.27`. O README diz isso.
- **Custo de benchmark no CI**: `go test` não roda benchmarks (sem `-bench`), então o
  CI não paga o tempo extra; o portão de alocação roda em ~0,1s.

## Evidências

```text
goos: linux  goarch: amd64  cpu: Intel(R) Core(TM) i3-9350KF CPU @ 4.00GHz
BenchmarkEvaluate-4               38478140   31.06 ns/op   0 B/op   0 allocs/op
BenchmarkEvaluate-4               37620500   31.09 ns/op   0 B/op   0 allocs/op
BenchmarkEvaluate-4               36662962   31.14 ns/op   0 B/op   0 allocs/op
BenchmarkEvaluateWithSegments-4   10061462  119.8 ns/op    0 B/op   0 allocs/op
BenchmarkEvaluateWithSegments-4   10053200  119.2 ns/op    0 B/op   0 allocs/op
BenchmarkEvaluateWithSegments-4   10083818  119.7 ns/op    0 B/op   0 allocs/op
```

- Repetição independente (1 rodada isolada): `31.63 ns/op` e `120.1 ns/op` — dentro
  da mesma faixa, sem regressão.
- `TestEvaluateZeroAlloc` → `PASS` (0 e 0 alocações, sem segmentos e com segmentos).
- `go test -race -count=1 ./...` → verde.

## Próximos passos

- FLAG-19 (E4.1): métricas Prometheus por rota devem reusar esta medição como base.
- FLAG-22 (E4.4): o load test k6 compara a avaliação real servida por HTTP com
  estes números de função pura.
