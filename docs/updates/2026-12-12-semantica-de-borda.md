# Atualização — Semântica de borda da avaliação

- **Card:** FLAG-2 — E1.1 — Semântica de borda (usuário vazio, rollout 0/100, flag inexistente)
- **Data:** 2026-12-12
- **Branch:** `feat/flag-2-semantica-de-borda`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/1
- **Merge:** d494963 (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

O `internal/engine` do esqueleto tinha só um `Decide(context) bool` que sempre
devolvia `false`: qualquer semântica de rollout seria uma decisão implícita tomada
de improviso no primeiro consumidor. O card FLAG-2 pede exatamente o contrário —
uma **tabela de casos** em que cada decisão de borda está escrita e testada.

Três bordas estavam em aberto e cada uma tem resposta "razoável" nas duas direções:

1. **flag inexistente** — erro, default `false`, ou panic?
2. **rollout 0 e 100** — limites curtos-circuitados, ou passam pelo hash?
3. **usuário vazio** — liga, desliga, ou erro?

## Decisão

`Flag` (Enabled + Rollout) e `Catalog` (`Get(name) (Flag, bool)`) entram no domínio,
e `Evaluate(catalog, name, ctx) bool` fixa as regras. Todas as cinco regras estão
comentadas no código e numeradas na tabela de teste:

| Caso | Decisão | Por quê |
|---|---|---|
| flag inexistente | `false` | flag removida = feature desligada; erro na borda de leitura derrubaria caminho quente |
| catálogo `nil` | `false` | não-panic em caminho quente; nil = "nada configurado" |
| nome vazio | `false` | nome vazio não casa com chave de catálogo |
| flag `Enabled=false` | `false`, mesmo com Rollout 100 | o kill switch é absoluto |
| `Rollout >= 100` | `true` (sem hash) | 100% não depende de usuário e não aloca |
| `Rollout <= 0` | `false` (sem hash) | 0% é desligado, não "sorteio que pode acertar" |
| usuário vazio, rollout parcial | `false` | sem chave não há bucket; ligar todos seria decisão implícita |
| usuário não vazio, rollout parcial | hash FNV-1a(`name` + sep + `UserID`) % 100 < Rollout | determinístico e estável entre processos |

O hash inclui o nome da flag: trocar de flag muda a distribuição de propósito, para
uma flag nova não cair nos mesmos usuários que a anterior (evita sobrecarregar um grupo
pequeno com todos os experimentos).

Alternativas descartadas:

- **erro em flag inexistente**: obrigaria cada chamador do caminho quente a decidir o
  que fazer com o erro — a decisão implícita que o card proíbe.
- **usuário vazio dentro do rollout**: ligaria 100% no caso `Rollout > 0` sem chave,
  o que é pior que a alternativa conservadora.
- **hash só do UserID**: colidiria grupos entre flags diferentes e impediria medição
  de experimentos independentes.

## Diagrama

```mermaid
flowchart TD
  A[Evaluate catalog, name, ctx] --> B{catálogo nil?}
  B -->|sim| Z[false]
  B -->|não| C{flag existe?}
  C -->|não| Z
  C -->|sim| D{Enabled?}
  D -->|não| Z
  D -->|sim| E{Rollout >= 100?}
  E -->|sim| Y[true]
  E -->|não| F{Rollout <= 0?}
  F -->|sim| Z
  F -->|não| G{UserID vazio?}
  G -->|sim| Z
  G -->|não| H[hash FNV-1a name+sep+UserID % 100 < Rollout]
  H --> I[bucket < Rollout]
```

## Mudanças

- `internal/engine/evaluate.go` (novo): `Flag`, `Catalog`, `Evaluate` e `bucket`.
- `internal/engine/evaluate_test.go` (novo): tabela de 11 casos + teste de flag
  desligada + teste de determinismo. `memCatalog` e `nilCatalog` são os dublês.
- `internal/engine/engine.go`: `Decide` continua no esqueleto — será removido
  quando ninguém mais depender dele (o servidor ainda não consome o engine).
- `docs/updates/2026-12-12-semantica-de-borda.md`: esta doc.

## Trade-offs

- **`Decide` ainda existe**: dois pontos de entrada no mesmo pacote podem confundir.
  Fica para o primeiro consumidor (FLAG-7, CRUD, ou FLAG-14, cache) trocar de um para o outro.
- **Usuário vazio nunca entra em rollout parcial**: um cliente que esqueça de mandar
  o ID não vê a flag. É conservador e documentado; o FLAG-17 (SDK TS) precisa refletir isso.
- **Hash FNV-1a** é estável entre processos e barato, mas não é uma função sensível a
  distribuição perfeita — para 50% observamos desvio nos testes de universo pequeno e
  isso é esperado.

## Evidências

- `docker run --rm -v "$PWD:/src" -w /src golang:1.27 go test -race -count=1 ./...`
  → `ok github.com/Cyber-Quest/flagforge/internal/engine 1.015s`
- `gofmt -l .` → vazio (formatado)
- `go vet ./...` → sem saída
- Vermelho antes do código: 2 subtestes e a checagem de distribuição falharam com o
  stub `return false` (`evaluate_test.go:64` e `:84`), como esperado.
- Ambiente: o Smart App Control desta máquina bloqueia qualquer `.exe` Go no Windows;
  o ciclo roda em container `golang:1.27` (Linux/amd64). Números de benchmark deste
  projeto são **Linux**, não Windows.

## Merge

- Squash merge em `main`: `d494963` — `[FLAG-2] Semantica de borda da avaliacao (#1)`.
- CI do PR: run 49011624578, verde (34s).

## Próximos passos

- FLAG-3 (E1.2): variações tipadas (`Variant`) sobre este avaliador.
- FLAG-4 (E1.3): regras por segmento — `Context.Segments` já existe, ainda não é lido.
- FLAG-5 (E1.4): `BenchmarkEvaluate` com orçamento de 0 alocações sobre `Evaluate`.
