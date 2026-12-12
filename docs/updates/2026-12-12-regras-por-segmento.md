# Atualização — Regras por segmento (plan=pro, region=BR)

- **Card:** FLAG-4 — E1.3 — Regras por segmento
- **Data:** 2026-12-12
- **Branch:** `feat/flag-4-regras-por-segmento`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/3
- **Merge:** 1790438 (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

O rollout do FLAG-2/FLAG-3 é uma probabilidade por usuário. Isso não resolve o caso
mais comum de uma flag em produção: "libera para quem é `plan=pro` **e** `region=BR`".
Antes existia apenas `Context.Segments` — um mapa que ninguém lia.

O card pede um avaliador de `map[string]string` com **precedência clara**, testado com
três segmentos combinados.

## Decisão

`SegmentRule{Match, Enabled, Value}` e `Flag.Segments []SegmentRule`:

1. **A ordem da lista é a precedência.** A primeira regra que casa com todos os pares
   de `Match` decide. Não há pontuação de especificidade: quem quer a regra mais
   específica primeiro declara assim. É previsível, explicável e não surpreende.
2. **A regra decide os dois eixos.** Não só a variação: `Enabled` força liga/desliga.
   Sem isso, uma flag com rollout 0 não teria como ser ligada para um segmento.
3. **Kill switch vence sempre.** `Evaluate`/`VariantFor` checam `Enabled` **antes** de
   qualquer segmento: `Enabled=false` continua apagando tudo, como no FLAG-2.
4. **Sem segmentos no contexto, nenhuma regra casa.** `firstMatching` retorna cedo
   quando `len(ctx.Segments) == 0`, então cai no rollout normal.

Alternativas descartadas:

- **Pontuação por especificidade** (regra com 3 pares vence a de 2): duas regras de
  mesmo peso ficam com ordem indefinida — precedência implícita, que o FLAG-2 proíbe.
- **Avaliar a regra e o rollout como AND**: "segmento casa e passa no rollout" faz
  com que liberar para 100% de `plan=pro` dependesse de um rollout configurado, o que
  duplica a decisão para quem configura.
- **Mapa `Match` vazio casando todos**: deliberadamente não usado hoje (a regra
  "catch-all" seria ambígua); se precisar, vira regra explícita com `Match: {}` e o
  teste documenta a intenção.

## Diagrama

```mermaid
flowchart TD
  A[Evaluate / VariantFor] --> B{Enabled?}
  B -->|não| Z[false / Default, false]
  B -->|sim| C{ctx.Segments vazio?}
  C -->|sim| R[rollout normal do FLAG-2]
  C -->|não| D{primeira regra que casa?}
  D -->|nenhuma| R
  D -->|sim| E{rule.Enabled?}
  E -->|sim| Y[true / rule.Value, true]
  E -->|não| Z
```

## Mudanças

- `internal/engine/segment.go` (novo): `SegmentRule`, `matches`, `firstMatching`.
- `internal/engine/evaluate.go`: `Flag.Segments`; `evaluated` consulta a regra antes do rollout.
- `internal/engine/variant.go`: `VariantFor` devolve `rule.Value/true` ou `Default/false`
  quando a regra casa.
- `internal/engine/segment_test.go` (novo): 6 casos de precedência + decisão por
  segmento + kill switch vencer.
- `docs/updates/2026-12-12-regras-por-segmento.md`: esta doc.

## Trade-offs

- **Regra que casa e está `Enabled=false`** devolve `Default, false` — não herda o
  rollout. É a semântica mais conservadora e a única que não surpreende.
- **Ordem é contrato**: o CRUD (FLAG-7) e o Postgres (FLAG-13) precisam persistir
  `Segments` **em ordem**; se virarem UUID sem `position`, a precedência fica
  indefinida. Fica registrado como risco do FLAG-13.
- **`Match` vazio** casaria tudo, mas o avaliador hoje retorna cedo com contexto sem
  segmentos: uma regra catch-all só funciona para quem manda ao menos um segmento.

## Evidências

- Vermelho antes do código: `undefined: SegmentRule` e `unknown field Segments`.
- `go test -race -count=1 ./...` → `ok ... 1.017s`
- `go test -v -run 'TestSegment|TestKillSwitch' ./internal/engine` → 8 passando,
  incluindo os 6 casos de precedência e o kill switch.
- `gofmt -l .` → vazio.

## Próximos passos

- FLAG-5 (E1.4): benchmark com orçamento de alocação — a lista de regras é o novo
  ponto quente a medir.
- FLAG-7 (E2.1): o CRUD precisa aceitar `Segments` na ordem enviada.
