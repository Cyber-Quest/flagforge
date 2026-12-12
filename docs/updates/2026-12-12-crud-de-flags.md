# Atualização — CRUD de flags com validação e 409 em conflito

- **Card:** FLAG-7 — E2.1 — CRUD de flags
- **Data:** 2026-12-12
- **Branch:** `feat/flag-7-crud-de-flags`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/5
- **Merge:** 1927e00 (squash em 2026-12-12)
- **Autor:** Wesley Campana

## Contexto

Depois do E1 o avaliador era uma função pura, sem nenhuma forma de criar ou
alterar uma flag: `Flag` só existia dentro dos testes. O FLAG-7 abre a primeira
superfície HTTP — e com ela a primeira pergunta incômoda: **o que acontece quando
duas pessoas editam a mesma flag?**

Edição perdida silenciosa é a pior resposta possível. Daí o `409`.

## Decisão

`internal/httpapi` com uma função `Handle(method, path, body) (status, body)` como
única porta de entrada — o servidor real e os testes usam a mesma função. Isso
elimina o teste de API que "sobe uma porta e dorme 100ms esperando".

Endpoints do FLAG-7:

| Rota | Comportamento |
|---|---|
| `POST /v1/projects/{p}/flags` | valida e cria; `422` com `errors` por campo quando inválido |
| `GET /v1/projects/{p}/flags/{key}` | `200` ou `404` |
| `PATCH /v1/projects/{p}/flags/{key}` | exige `ifVersion`; `409` se a base mudou |
| `GET /v1/projects/{p}/flags/{key}/variation` | `?variation=` do FLAG-3, com tipo JSON nativo |

Regras de validação explícitas:

| Campo | Regra |
|---|---|
| `key` | `^[a-z0-9][a-z0-9_.-]{0,62}$` |
| `kind` | `bool`, `string` ou `number` |
| `rollout` | 0–100 |
| `default` / `variations` | JSON do tipo do `kind` |
| `segments[].match` | não vazio (vazio casaria todos os contextos) |
| `ifVersion` (PATCH) | obrigatório; ausência é `422`, divergência é `409` |

Alternativas descartadas:

- **`If-Match` com ETag** em vez de `ifVersion` no corpo: mais RESTful, mas o corpo
  é XML-able e testável por JSON puro sem montar headers; o `409` carrega a versão
  atual na mensagem para o cliente se recuperar.
- **`PUT` idempotente**: não expressa "atualize só este campo" nem preserva a
  ordem de `Segments` que o FLAG-4 exige.
- **427/412 em vez de 409**: `412` é condicional de pre-condição HTTP; `409` é o
  que o card pede e o que o cliente consegue tratar.

## Diagrama

```mermaid
sequenceDiagram
  participant C as Cliente
  participant S as Handle
  participant R as Repo
  C->>S: PATCH /v1/projects/p/flags/x {ifVersion:1}
  S->>R: Get(p,x)
  R-->>S: Record{Version:2}
  alt versão divergente
    S-->>C: 409 conflito (você enviou 1, atual é 2)
  else versão confere
    S->>S: valida campos
    S->>R: Put(Record{Version:3})
    S-->>C: 200 Record
  end
```

## Mudanças

- `internal/httpapi/server.go` (novo): `Record`, `Repo`, `Server.Handle`, rotas
  de criação/leitura/edição/variação e validação.
- `internal/httpapi/memrepo.go` (novo): `MemRepo` (mapa + mutex), substituível no FLAG-13.
- `internal/httpapi/crud_test.go` (novo): 7 validations, criação, conflito 409,
  PATCH sem versão, 404 e variação tipada.
- `cmd/server/main.go`: servidor HTTP real passa a delegar em `Handle`.
- `docs/updates/2026-12-12-crud-de-flags.md`: esta doc.

## Trade-offs

- **Autenticação não existe ainda** (FLAG-8): qualquer um edita. É o próximo card e
  por isso não há middleware aqui.
- **`Record` vira o contrato do Postgres** (FLAG-13): a interface
  `Repo` é o que mantém o custo baixo.
- **`PATCH` substitui `segments` por inteiro** quando presente: sem patch parcial
  dentro da lista, a ordem (precedência do FLAG-4) fica explícita.

## Evidências

- Vermelho antes do código: `undefined: Record`, `undefined: Server`.
- `go test -race -count=1 ./...` → `ok engine 1.017s` + `ok httpapi 1.018s`
- `go test -v -run 'TestCreate|TestPatch|TestVariation|TestGetFlag' ./internal/httpapi`
  → 13 passando (7 de validação, conflito, 404, variação tipada).
- `gofmt -l .` → vazio.

## Próximos passos

- FLAG-8 (E2.2): middleware de API key em tempo constante em frente a `Handle`.
- FLAG-9 (E2.3): toda escrita aqui passa a registrar auditoria.
- FLAG-13 (E3.1): `PostgresRepo` implementando a mesma interface.
