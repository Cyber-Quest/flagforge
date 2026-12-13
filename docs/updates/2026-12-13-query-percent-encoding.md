# Atualização — Segmento ignorado quando a query vem percent-encoded

- **Card:** FLAG-21 (bug encontrado na validação do deploy público)
- **Data:** 2026-12-13
- **Branch:** `fix/segment-query-encoded`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/17
- **Merge:** 164b3a0 (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

Na validação do deploy no Vercel, a flag `pricing-limit` (regra `plan=pro` →
`100`, default `10`) respondia **10 com `enabled:true`**. Ou seja: a flag ligava,
mas a regra de segmento era ignorada. Localmente, com o mesmo commit, o mesmo
`curl` devolvia `100`.

## Causa raiz

`parseContext` fazia split manual da query (`strings.Split(query, "&")` e
`IndexByte(seg, ':')`) **sem URL-decode**.

O cliente de verdade — e o SDK Go, que monta a URL com `url.Values.Encode` —
codifica `:` como `%3A`. O Vercel (proxy de borda) também re-codifica caracteres
reservados. Então a API recebia `segment=plan%3Apro`, não achava o `:` e
descartava o par **em silêncio**, caindo no default.

Por que dois testes verdes não pegaram:

| Suíte | O que exercitava | Por que passava |
|---|---|---|
| `internal/httpapi` | `parseContext` chamado direto com `plan:pro` cru | nunca viu `%3A` |
| `sdk/go` | SDK contra `httptest` **falso** | o servidor falso não parseia nada |

A combinação que quebra — **SDK real contra API real** — não existia.

## Decisão

Trocar o parser manual por `url.ParseQuery`, que decodifica percent-encoding e
trata `+` como espaço, e aceitar múltiplos parâmetros `segment=`
(um por chamada), além da forma vírgula (`plan:pro,region:BR`).

Também foi criado o teste que faltava: `sdk/go/integration_test.go` sobe a API
real em `httptest` e avalia pelo SDK, com segmento. É o teste que reproduz o bug
e impede a reincidência.

Alternativas descartadas:

- **codificar o `:` na saída do SDK** (`%253A`): só empurraria o problema para o
  próximo cliente; qualquer proxy pode re-codificar.
- **exigir `segment` em JSON no body**: mudaria o contrato público e quebraria
  SDKs já escritos; o problema é de parsing, não de formato.
- **aceitar só separador `,`**: manteria a API hostil a quem manda um
  `segment=` por parâmetro.

## Diagrama

```mermaid
sequenceDiagram
  participant SDK
  participant Borda as Proxy de borda (Vercel)
  participant API
  SDK->>Borda: segment=plan%3Apro   (url.Values.Encode)
  Borda->>API: segment=plan%3Apro   (re-codifica reservados)
  Note over API: ANTES: split manual, sem decode<br/>":" não encontrado → segmento descartado
  API-->>SDK: variation=10 (default) ❌
  Note over API: DEPOIS: url.ParseQuery decodifica<br/>"plan" → "pro"
  API-->>SDK: variation=100 ✅
```

## Mudanças

- `internal/httpapi/server.go`: `parseContext` usa `url.ParseQuery`; aceita
  `segment` repetido e a lista separada por vírgula.
- `internal/httpapi/context_test.go` (novo): 6 casos de decodificação
  (`%3A`, `%2C`, espaço em `user`, `segment` repetido, query vazia).
- `sdk/go/integration_test.go` (novo): SDK Go contra a API real (httptest),
  provando `plan=pro` → 100 e `plan=free` → 10.

## Trade-offs

- `url.ParseQuery` devolve erro em query malformada; nesse caso o contexto fica
  vazio (degrada para o default, sem 400). É o mesmo comportamento de antes para
  query inválida — não passar a rejeitar request por causa disso.
- O teste de integração importa `internal/httpapi` de dentro de `sdk/go`; é
  import de teste, não muda o contrato publicado do SDK.

## Evidências

Antes do fix, teste vermelho:

```
--- FAIL: TestParseContextDecodesPercentEncoding/dois-pontos_encodado
    Segments = map[], quer map[plan:pro]
--- FAIL: .../user_com_espaco_encodado
    UserID = "ana%20maria", quer "ana maria"
```

Depois, na API local reconstruída (`docker compose -p ff up -d --build api`):

```
?segment=plan:pro   → {"enabled":true,...,"variation":100}
?segment=plan%3Apro → {"enabled":true,...,"variation":100}
?segment=plan%3Afree→ {"enabled":true,...,"variation":10}
```

Suíte completa: 6 pacotes verdes com `-race`.

## Próximos passos

- Redeploy no Vercel com este commit e revalidar `/variation` com segmento.
- Vale um teste de contrato no CI que rode SDK contra API real também para o
  SDK TypeScript (hoje ele também fala com servidor falso).
