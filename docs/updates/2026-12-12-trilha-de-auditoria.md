# Atualização — Trilha de auditoria append-only

- **Card:** FLAG-9 — E2.3 — Trilha de auditoria
- **Data:** 2026-12-12
- **Branch:** `feat/flag-9-auditoria`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/7
- **Merge:** b7951bc (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Com o CRUD (FLAG-7) e a API key (FLAG-8), o serviço já aceita escrita autenticada.
Mas não existe resposta para "quem desligou a flag checkout às 14h de ontem?" —
e essa resposta é o que separa um serviço operável de um brinquedo.

O card pede "quem mudou, de/para, quando + GET /v1/audit", com o DoD de que a
alteração aparece na auditoria **sem campo editável**.

## Decisão

`Entry{At, Actor, Action, Project, Key, From, To}` e um `Auditor` com apenas
`Append` e `List`:

1. **Só escrita aceita entra na trilha.** Um PATCH que dá `409`, um create que dá
   `422` e qualquer leitura **não** geram linha — senão a trilha vira log de
   tentativa e não de mudança.
2. **O ator é o `label` da chave**, não o header. `HandleAuth` resolve a chave
   antes (`admin`, `reader`) e passa para `handleAs`; o `Handle` puro continua
   registrando `anonymous`.
3. **A API não tem escrita na trilha.** `PATCH`/`PUT`/`DELETE /v1/audit` devolvem
   `405` antes de qualquer roteamento — append-only por construção, não por falta
   de handler.
4. **`List` devolve cópia.** Testado: mutar o slice devolvido não altera a trilha.
   É a diferença entre "em memória" e "editável".
5. **`from`/`to` são snapshots** dos campos de configuração (enabled, rollout, kind,
   default, variations, segments, version). Sem secrets, sem histórico de chave.

Alternativas descartadas:

- **Logar toda requisição**: a trilha viraria log de acesso; auditoria perde o
  sentido quando misturada com ruído.
- **`entry.id` + rota de edição**: o card proíbe explicitamente campo editável.
- **Guardar o `UpdatedBy` do corpo do PATCH**: aceitaria valor vindo do cliente
  sem prova de identidade. O ator vem da chave autenticada.

## Diagrama

```mermaid
sequenceDiagram
  participant C as Cliente
  participant H as HandleAuth
  participant A as Auditor
  participant R as Repo
  C->>H: PATCH /v1/projects/p/flags/x (Bearer sk_admin_...)
  H->>H: Authenticate -> actor="admin"
  H->>R: Get(p,x) [antes]
  H->>R: Put(versao+1) [depois]
  H->>A: Append{At, Actor:"admin", Action:"update", From, To}
  H-->>C: 200
  Note over A: GET /v1/audit?project=p devolve a trilha<br/>PATCH/PUT/DELETE -> 405
```

## Mudanças

- `internal/httpapi/audit.go` (novo): `Entry`, `Auditor`, `MemAudit` com `Append`/`List` (cópia).
- `internal/httpapi/audit_handler.go` (novo): `record`, `snapshot`, `auditList`
  com filtros `project`, `key`, `limit` (mais recente primeiro).
- `internal/httpapi/server.go`: `Server.audit`, `WithAudit`, `HandleAuth` resolve o
  ator, `handleAs` com `createAs`/`patchAs` e o atalho de `/v1/audit`.
- `internal/httpapi/audit_test.go` (novo): 6 testes (escrita, leituras, recusadas,
  endpoint, append-only por método, cópia).
- `cmd/server/main.go`: liga `NewMemAudit()`.
- `docs/updates/2026-12-12-trilha-de-auditoria.md`: esta doc.

## Trade-offs

- **Trilha em memória**: perde tudo no restart. O FLAG-13 troca por `INSERT` no
  Postgres com a mesma interface — é o motivo de o `Auditor` ser uma interface.
- **Sem hash de encadeamento**: append-only garante que a *API* não edita; um
  operador com acesso ao banco pode. Encadear hashes (cada entrada referencia o
  hash anterior) fica como dívida, registrada aqui.
- **`limit` máximo 1000** e ordem decrescente: paginação por cursor entra quando a
  trilha passar de memória.

## Evidências

- Vermelho antes do código: `undefined: MemAudit`, `undefined: Entry`,
  `WithAudit undefined`.
- Um ajuste de teste: `snapshot` guarda `rollout` como `int` no mapa — o teste
  comparava com `float64(10)`; corrigido para o tipo real.
- `go test -race -count=1 ./...` → `ok auth`, `ok engine`, `ok httpapi`
- `go test -v -run TestAudit ./internal/httpapi` → 6/6 passando.

## Próximos passos

- FLAG-10 (E2.4): rate limit por chave — depois de ter autor, faz sentido limitar
  por autor.
- FLAG-13 (E3.1): `PostgresAudit` com `INSERT` e a mesma interface.
- Dívida: encadeamento de hash para detectar adulteração fora da API.
