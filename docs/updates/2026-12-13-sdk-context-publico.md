# Atualização — SDK Go com contexto público (bug FLAG-32)

- **Card:** FLAG-32 — BUG — SDK Go inutilizável fora do módulo
- **Data:** 2026-12-13
- **Branch:** `fix/flag-32-sdk-context-publico`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/26
- **Merge:** b30008d (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

Achado ao escrever os exemplos de uso do README. Qualquer aplicação fora do
módulo `github.com/Cyber-Quest/flagforge` não compila com o SDK:

```
use of internal package github.com/Cyber-Quest/flagforge/internal/engine not allowed
```

`Bool/String/Number` recebiam `engine.Context` — tipo de `internal/`. O SDK
funcionava só para quem está dentro do próprio repositório.

## Causa

O SDK nasceu dentro do módulo e emprestou tipos do avaliador na API pública. A
regra de `internal` do Go proíbe importar esse caminho de outro módulo, então o
exemplo mais básico de uso (`app externa avaliando flag`) nunca compilaria.
Nenhum teste existente pegava: todos estavam dentro do módulo.

## Decisão

Tipo público no SDK:

```go
type Context struct {
	UserID   string
	Segments map[string]string
}
```

A tradução para `engine.Context` fica privada (`toEngineContext`). O snapshot
interno continua com `engine.Variant`, que não aparece em assinatura pública.
`go doc -all ./sdk/go` agora lista só tipos do pacote `sdk`.

Alternativas descartadas:

- **mover `Context` para um pacote público** (`pkg/engine`): quebraria a
  superfície do servidor e a doc de domínio; o problema era de fronteira do SDK.
- **aceitar `userID string, segments map[string]string` soltos**: funcionaria,
  mas três parâmetros repetidos em toda chamada e nenhum lugar para crescer
  (ex.: `IP`, `Country` no futuro).

## Diagrama

```mermaid
flowchart LR
  subgraph antes["Antes (quebrado para app externa)"]
    A1[sdk.Bool] -->|"engine.Context<br/>(internal/)"| A2[X não compila]
  end
  subgraph depois["Depois"]
    B1[sdk.Bool] -->|"sdk.Context<br/>(público)"| B2[sdk.go]
    B2 -->|toEngineContext| B3["engine.Context<br/>(interno)"]
    B3 --> B4[avaliação no servidor]
  end
```

## Mudanças

- `sdk/go/sdk.go`: `Context` público, `toEngineContext`, assinaturas de
  `Bool/String/Number`/`evaluate`/`encodeContext`.
- `sdk/go/context_test.go` (novo): usa **apenas** o tipo público, com os três
  retornos tipados.
- `sdk/go/sdk_test.go`, `sdk/go/integration_test.go`: passam a usar
  `Context`; teste de integração (SDK × API real) segue verde.

## Evidências

```
go doc -all ./sdk/go | grep 'engine\.'   # nenhuma ocorrência (antes: 3)
func (c *Client) Bool(ctx context.Context, key string, flagCtx Context) (bool, error)
func (c *Client) Number(...) Context
func (c *Client) String(...) Context
type Context struct
```

Suíte completa: 6 pacotes verdes com `-race`, incluindo o teste de integração
SDK × API que reproduziu o bug de segmento no PR #17.

## Trade-offs

- **Breaking change** no SDK: quem já usava (só testes internos) teve de trocar
  `engine.Context` por `Context`. Antes do primeiro consumidor externo é o
  momento barato para quebrar.
- `Segments` continua `map[string]string` sem copy: o cliente pode mutar o mapa
  depois da chamada. Copiar custaria alocação em cada avaliação — o contrato
  documentado é "não mutar durante a chamada".

## Próximos passos

- README com exemplos de uso por linguagem usando a API pública.
- Considerar versão publicada do SDK (`go get` de tag) quando houver consumidor.
