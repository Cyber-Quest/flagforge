# Atualização — Documentação pública: Swagger UI em /docs com exemplos

- **Card:** FLAG-34 — Documentação OpenAPI pública com exemplos de request
- **Data:** 2026-12-13
- **Branch:** `feat/flag-34-docs-publicas`
- **PR:** (preencher ao abrir)
- **Autor:** Wesley Campana

## Contexto

O spec OpenAPI 3.1 existia em `docs/openapi.yaml`, validado no CI — mas só dentro
do repositório. Quem quisesse testar a API tinha que ler YAML ou montar `curl` na
mão, e os poucos exemplos estavam incompletos (só request de criação).

Pedido: documentação pública e com exemplo de request.

## Decisão

Servir a documentação **pela própria API**:

| Rota | O que entrega |
|---|---|
| `GET /docs` | Swagger UI (CDN) apontando para o spec no próprio host, com **Try it out** e `Authorize` |
| `GET /openapi.yaml` | o spec OpenAPI 3.1 cru, embutido no binário |

Ambas são **públicas** (como `/healthz` e `/metrics`): documentação não é dado.

O spec é embutido pelo pacote `docs` (`//go:embed openapi.yaml`), então o contrato
publicado é **sempre o da versão que está no ar** — não existe cópia em outro
hosting para desatualizar.

Exemplos adicionados (request e response):

- `POST /flags`: request booleana/string + resposta `201` completa;
- `PATCH /flags/{key}`: kill switch (`{"ifVersion":1,"enabled":false}`), rollout e
  regra de segmento + resposta `200`;
- `GET /variation`: exemplo de `user=alice`, `segment=plan:pro,region:BR` e
  respostas tipadas (bool, string, número);
- `GET /audit`: exemplo de trilha com `from`/`to`.

`servers` tem duas entradas: o deploy público e a **própria origem (`/`)** — assim
o "Try it out" funciona tanto em produção quanto no Swagger UI local, sem trocar
configuração.

Alternativas descartadas:

- **GitHub Pages**: criaria um segundo endereço para o mesmo contrato e um passo
  de publicação a mais; a API já é pública e sabe servir o próprio spec.
- **Redoc**: bonito para leitura, mas não tem "Try it out" — o pedido era testar.
- **Embutir o JS do Swagger no binário**: inflaria a imagem distroless (~1 MB) por
  uma página de documentação; CDN resolve.

## Diagrama

```mermaid
sequenceDiagram
  participant U as navegador
  participant API as flagforge (/docs)
  participant CDN as unpkg (swagger-ui)
  U->>API: GET /docs
  API-->>U: HTML (Swagger UI config)
  U->>CDN: baixa JS/CSS
  U->>API: GET /openapi.yaml
  API-->>U: spec embutido (application/yaml)
  U->>API: "Try it out" -> GET /v1/projects/web/flags/checkout/variation
  API-->>U: resposta real (com Authorize preenchido)
```

## Mudanças

- `docs/embed.go` (novo): `docs.OpenAPI` via `//go:embed`.
- `internal/httpapi/docs.go` (novo): `/docs` (HTML) e `/openapi.yaml`, fora do
  pipeline de autenticação.
- `internal/httpapi/server.go`: Handler serve as rotas de documentação antes auth.
- `docs/openapi.yaml`: exemplos de request/response, `servers` (público + mesma
  origem), descrição com os links de docs.
- `internal/httpapi/docs_test.go` (novo): `/docs` e `/openapi.yaml` públicos com
  content-type certo; spec tem exemplos concretos.
- `README.md`: link para `/docs`.

## Trade-offs

- **Dependência de CDN** para o Swagger UI: sem internet no navegador a página
  fica em branco (o spec continua acessível em `/openapi.yaml`).
- **Spec público** revela o contrato (inclusive rotas e formatos). É o objetivo —
  a API é autenticada por chave, e o contrato já era versionado no repo público.
- **Try it out expõe a chave no navegador** (`persistAuthorization`): é
  conveniência de demo; use uma chave de escopo `read` e rotacione quando quiser.

## Evidências

Container com a imagem de deploy (sem API key):

```
GET /docs          200  text/html  1464 bytes
GET /openapi.yaml  200  application/yaml  17971 bytes
```

Lint do spec: `npx @redocly/cli@1 lint docs/openapi.yaml` → **válido, 0
warnings**. Suíte: 6 pacotes verdes com `-race` (inclui Postgres).

Produção após o deploy: <https://flagforge-theta.vercel.app/docs>

## Próximos passos

- Publicar o SDK (tag + `go get`) para os exemplos terem versão fixa.
- Se virar produto: gerar o spec a partir do código (hoje é escrito à mão e
  travado por teste de contrato).
