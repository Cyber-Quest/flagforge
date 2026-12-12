# Atualização — Rate limit por API key (token bucket)

- **Card:** FLAG-10 — E2.4 — Rate limit por API key
- **Data:** 2026-12-12
- **Branch:** `feat/flag-10-rate-limit`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/8
- **Merge:** 857dc1b (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Com chave e auditoria (FLAG-8/FLAG-9), uma chave vazada ou um cliente em loop
consegue derrubar o serviço: não havia nenhum limite. O card pede token bucket
**por chave**, com headers de limite e teste de rajada e recuperação.

## Decisão

`internal/ratelimit.Bucket` com relógio injetado (`New(rate, burst, now)`), para
que rajada e recuperação sejam testadas sem `sleep`. Ligado em `handleFull`:

| Situação | Resposta |
|---|---|
| dentro do limite | headers `X-RateLimit-Limit`, `X-RateLimit-Policy`, `X-RateLimit-Remaining` |
| rajada estourada | `429` + `Retry-After` + `X-RateLimit-Remaining: 0` |
| rota pública (`/healthz`, `/v1/schema`) | não consome token |
| escopo negado (403) ou chave inválida (401) | não consome token |

O limite é **por `label` da chave**, não por IP: quem faz a rajada é a credencial,
e duas chaves do mesmo cliente não se derrubam. O `429` **não entra na auditoria** —
não é mudança de estado.

### O bug que o teste pegou (e o que ele ensinou)

A primeira versão do teste assumia que, depois de `Allow` negar, o crédito
acumulado congelava. Não congela: o token bucket soma `elapsed*rate` a cada
chamada, então uma negação **credita** o que passou. O teste falhava não porque o
bucket estava errado, mas porque a asserção descrevia um motor que não existe.

Duas consequências reais no código:

1. **`last` avança sempre**, inclusive com o bucket cheio — senão o tempo parado no
   cheio viraria crédito depois do consumo (bug de verdade, corrigido).
2. **Arredondamento de fronteira exata**: 200ms em 10/s dá `1.9999999…`; o crédito
   arredonda ao inteiro mais próximo quando está a menos de `1e-9`, **sem somar
   epsilon** (somar acumulava e fazia 0.5 + 0.5 passar de 1).

Alternativas descartadas:

- **janela fixa (contador por minuto)**: permite 2× o limite na virada da janela.
- **rate limit por IP**: atrás de proxy/NAT, um cliente derruba o outro.
- **`429` auditado**: a trilha é de mudança de estado, não de tráfego.

## Diagrama

```mermaid
sequenceDiagram
  participant C as Cliente
  participant H as handleFull
  participant B as Bucket
  participant R as Rotas
  C->>H: GET /v1/... (Bearer sk_...)
  H->>H: Authenticate -> key.Label
  H->>B: Allow(label)
  alt sem token
    B-->>H: false
    H-->>C: 429 Retry-After, X-RateLimit-Remaining: 0
  else token consumido
    B-->>H: true
    H->>R: handleAs(...)
    R-->>C: 200 + X-RateLimit-Remaining
  end
```

## Mudanças

- `internal/ratelimit/bucket.go` (novo): token bucket com relógio injetado,
  `Allow`, `Remaining`, `RetryAfter`, `Rate`, `Burst`.
- `internal/ratelimit/bucket_test.go` (novo): 8 testes (rajada, recuperação
  parcial, recuperação por tempo total, reenchimento, resíduo fracionário,
  crédito entre negações, chave por bucket, `Retry-After`).
- `internal/httpapi/server.go`: `WithRateLimit`, `handleFull` (status, body,
  headers), headers de limite e `429`.
- `internal/httpapi/ratelimit_test.go` (novo): rajada, headers no sucesso,
  limites independentes por chave, escrita limitada e não auditada, rota pública.
- `docs/updates/2026-12-12-rate-limit.md`: esta doc.

## Trade-offs

- **Estado em memória**: reiniciar o processo devolve os tokens. Com múltiplas
  réplicas (E4) o limite vira por instância — dívida real, registrada para o
  FLAG-19/21.
- **Sem limpeza de `state`**: chaves descartadas continuam no mapa. Aceitável com
  poucas chaves; vira vazamento com chave por usuário. Dívida para quando houver
  chaves dinâmicas.
- **`rate`/`burst` fixos no código** até existir configuração por chave.

## Evidências

- Vermelho antes do código: `undefined: New` em `internal/ratelimit`.
- Caminho até o verde incluiu 3 correções reais no bucket (last parado no cheio,
  epsilon somado acumulando, arredondamento de fronteira) e a reescrita do teste
  que descrevia comportamento inexistente.
- `go test -race -count=1 ./...` → `ok auth`, `ok engine`, `ok httpapi`,
  `ok ratelimit`
- `go test -v ./internal/ratelimit` → 8/8 · `./internal/httpapi -run TestRateLimit`
  → 5/5 passando.

## Próximos passos

- FLAG-11 (E2.5): o OpenAPI precisa documentar o `429` e os headers de limite.
- FLAG-19 (E4.1): métricas de `429` por rota.
