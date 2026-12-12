# Atualização — Cache local com TTL e endpoint de revision

- **Card:** FLAG-14 — E3.2 — Cache local com TTL
- **Data:** 2026-12-12
- **Branch:** `feat/flag-14-cache-revision`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/11
- **Merge:** 85bbd5f (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Depois do FLAG-13, cada avaliação faz um `SELECT` no Postgres. Com 200 rps
(FLAG-22) isso é 200 queries/s por instância para ler dados que mudam algumas
vezes por dia. O card pede cache com TTL **e** invalidação por revision — a
revision é o que permite ao cliente (SDK) decidir se o próprio snapshot ficou
avelho.

## Decisão

`internal/cache` com três garantias:

1. **TTL por entrada** (`FLAGFORGE_CACHE_TTL`, default 30s): N avaliações dentro
   da janela custam 1 consulta. Relógio injetado, então o teste não dorme.
2. **Negative caching**: flag inexistente também é guardada. Sem isso, um cliente
   pedindo flag que não existe martela o banco — e é justamente o caso do FLAG-2.
3. **`Invalidate(project)` em toda escrita aceita** — no mesmo ponto que registra
   a auditoria — e a **revision muda** a cada invalidação. `GET /v1/revision`
   devolve o identificador atual.

A revision é um hash FNV do contador interno: monótona e curta, suficiente para
"mudou/não mudou". Ela **não** é um relógio nem promete ordenação entre réplicas
(ver trade-offs).

Alternativas descartadas:

- **cache global com invalidação total a cada escrita**: com múltiplos projetos,
  uma escrita em `p1` descartaria o cache inteiro.
- **revision = timestamp de `updated_at` máximo**: exige query no banco a cada
  read de revision, exatamente o que o cache veio evitar.
- **`sync.Map`**: o mapa normal com `RWMutex` é mais simples e o perfil de acesso
  (muitas leituras, poucas invalidações) é atendido.

## Diagrama

```mermaid
sequenceDiagram
  participant C as Cliente
  participant S as Servidor
  participant K as Cache
  participant D as Postgres
  C->>S: GET /variation?user=u1
  S->>K: Get(project, key)
  alt dentro do TTL
    K-->>S: flag em memória
  else expirou
    K->>D: SELECT
    D-->>K: flag
  end
  S-->>C: variação
  C->>S: PATCH (escrita)
  S->>D: UPDATE
  S->>K: Invalidate(project) → revision++
  C->>S: GET /v1/revision
  S-->>C: revision nova
```

## Mudanças

- `internal/cache/cache.go` (novo): `Cache`, `Get`, `Invalidate`, `Revision`, `Len`.
- `internal/cache/cache_test.go` (novo): 5 testes (TTL, expiração, negative
  caching, invalidate fura o TTL, revision avança).
- `internal/httpapi/cache_handler.go` (novo): `WithCache`, `NewCacheFor`,
  `/v1/revision`, adaptador `cacheSource`.
- `internal/httpapi/server.go`: `variation` lê do cache; `invalidate` após
  `create`/`patch`.
- `internal/httpapi/cache_test.go` (novo): prova do DoD (20 avaliações ≤ 1
  consulta), invalidação em escrita e revision somente leitura.
- `cmd/server`: TTL configurável e cache ligado nos dois modos de repositório.
- `docs/updates/2026-12-12-cache-revision.md`: esta doc.

## Trade-offs

- **Revision é local à instância**: duas réplicas podem ter revisions diferentes
  com o mesmo conteúdo. O cliente só compara consigo mesmo, então funciona; para
  comparar entre réplicas (E4) será preciso um contador no banco.
- **TTL de 30s** é o atraso máximo depois de uma escrita feita **por outro
  processo** (fora desta instância). Escrita por esta instância é imediata.
- **Spy sem eviction por tamanho**: o mapa cresce com o número de flags lidas e
  só é esvaziado por `Invalidate`. Dívida para quando houver muitas flags.

## Evidências

- `go test -race ./internal/cache` → 5/5 passando.
- `go test -race ./internal/httpapi -run 'TestVariationUsesCache|TestWriteInvalidates|TestRevisionReadOnly'`
  → 3/3: **20 avaliações fizeram ≤ 1 consulta ao repositório** (DoD do card),
  escrita invalidou o snapshot e a revision mudou.
- `go test -race -count=1 ./...` → verde nos 5 pacotes.

## Próximos passos

- FLAG-16 (E3.4): o SDK Go usa `/v1/revision` para o polling e mantém fallback
  com o último snapshot quando o servidor some.
- FLAG-19 (E4.1): métrica de cache hit/miss.
