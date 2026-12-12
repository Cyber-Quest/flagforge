# Atualização — Variações tipadas (boolean, string, número)

- **Card:** FLAG-3 — E1.2 — Variações além de ligado/desligado
- **Data:** 2026-12-12
- **Branch:** `feat/flag-3-variacoes`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/2
- **Merge:** 16e39f8 (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Até o FLAG-2 a flag só respondia sim/não. Um experimento de preço, cor de botão
ou limite de concorrência não cabe nisso — e o card pede `Variant` no domínio com
contrato coberto por teste de API.

O ponto de atenção era o contrato JSON: `?variation=` precisa devolver `true`
sem aspas, `"azul"` com aspas e `42.5` sem aspas, porque quem consome é JS/Go e
uma string `"42.5"` obrigaria parsing de quem não deveria precisar.

## Decisão

`Variant{Kind, Bool, Str, Num}` com `Kind` explícito, e `MarshalJSON` que emite o
tipo nativo de acordo com `Kind`. Três escolhas:

1. **`KindBool` é o zero value.** A flag que não declara tipo continua sendo
   ligado/desligado, sem migração e sem `Kind` implícito escondido.
2. **`Default` e `Variations` vivem na `Flag`.** `VariantFor` herdou a regra de
   liga/desliga de `Evaluate` (via `evaluated`) em vez de reimplementar, para não
   existirem duas semânticas divergentes.
3. **O bucket escolhe a variação.** `Variations[bucket % len]` reusa o mesmo hash
   do rollout: determinístico e sem alocação. Um mesmo usuário vê a mesma
   variação enquanto o binário e a config não mudam.

Alternativas descartadas:

- **`any` no domínio**: perde a garantia de tipo na borda e move o erro para o
  consumidor.
- **Variação por flag desligada**: `VariantFor` devolve `Default, false` — o
  chamador sabe que não ligou, em vez de receber um valor que parece válido.

## Diagrama

```mermaid
flowchart TD
  A[VariantFor flag, name, ctx] --> B{evaluated: ligou?}
  B -->|não| D[Default, false]
  B -->|sim| C{len Variations == 0?}
  C -->|sim| E[bool true, true]
  C -->|não| F[bucket % len Variations]
  F --> G[Variations i, true]
```

## Mudanças

- `internal/engine/variant.go` (novo): `Kind`, `Variant`, `MarshalJSON`,
  `UnmarshalJSON`, `String` e `VariantFor`.
- `internal/engine/evaluate.go`: `Flag` ganha `Kind`, `Default` e `Variations`;
  a regra liga/desliga sai para `evaluated`, reusada por `Evaluate` e `VariantFor`.
- `internal/engine/variant_test.go` (novo): forma do JSON, `String`, bordas e
  divisão de população.
- `docs/updates/2026-12-12-variacoes.md`: esta doc.

## Trade-offs

- **`Kind` não valida a coerência** (`Kind: KindNumber` com `Str` preenchido não é
  erro). A validação de forma entra no CRUD (FLAG-7), onde há mensagem de erro para
  o usuário.
- **`Variations` é slice, não mapa**: a ordem importa para o bucket. Reordenar a
  lista troca a variação de quem está no mesmo bucket — entra como risco no FLAG-7.
- **Endpoint HTTP ainda não existe**: o FLAG-3 fixou o contrato no domínio; o
  `?variation=` só tem rota quando o CRUD (FLAG-7/FLAG-8) montar o servidor.

## Evidências

- `go test -race -count=1 ./...` no container → `ok ... 1.016s`
- `go test -v -run TestVariant ./internal/engine` → 12 asserções passando
  (`TestVariantJSONShape` com 7 subtestes, `TestVariantString`,
  `TestVariantForEdgeCases`, `TestVariantForSplitsPopulation`)
- Vermelho antes do código: `undefined: Variant`, `undefined: KindBool`,
  `undefined: KindString` e `undefined: KindNumber` — a tabela de tipos falhou
  antes de qualquer implementação.

## Próximos passos

- FLAG-4 (E1.3): regras por segmento — `VariantFor` e `Evaluate` passam a usar a
  chave do segmento que casar com o contexto.
- FLAG-7 (E2.1): validação de forma no CRUD e o endpoint `?variation=`.
