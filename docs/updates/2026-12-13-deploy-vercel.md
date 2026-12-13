# Atualização — Deploy público: Vercel (container) + Supabase (Postgres)

- **Card:** FLAG-21 — E4.3 — Deploy público com healthcheck
- **Data:** 2026-12-13
- **Branch:** `feat/flag-21-deploy-vercel`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/15
- **Merge:** ccb8df4 (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

O card pede um deploy público com healthcheck. O `Dockerfile` e o `/healthz` já
existiam desde o FLAG-15, mas apenas para o compose local: nada rodava fora da
máquina, e o compose não é acessível de fora da rede de casa.

A restrição de ambiente é dura: **sem cartão de crédito**. Isso elimina a maior
parte dos hosts de container (Fly, Railway, Cloud Run) e mantém duas opções:
Render free (com Postgres que **expira em 30 dias**) e Vercel Hobby.

## Decisão

Vercel roda a **imagem existente** como Function (preset Container) e o banco
fica no Supabase free. Nenhuma linha do servidor foi reescrita.

O detalhe que faz isso funcionar é o `Dockerfile.vercel`: sem ele, o Vercel
detecta o preset **Go** pelo `go.mod` da raiz e tenta tratar o projeto como
função Go — o que não serve, porque temos dois binários e um entrypoint próprio.
A doc do Vercel é explícita: `Dockerfile.vercel` tem precedência sobre a
detecção automática e força o preset Container.

Segundo detalhe: o router do Vercel encaminha para a env **`PORT`** (padrão
**80**). A imagem roda como `nonroot` distroless e não pode abrir a 80 — daí a
env `PORT=8080` no projeto, casando com o `EXPOSE 8080` da imagem.

Terceiro: a conexão **direta** do Supabase é IPv6-only e a saída do Vercel é
IPv4. O **Session pooler** (porta 5432, IPv4) aceita o protocolo normal e o pgx
funciona sem ajuste. O *Transaction pooler* (6543) não suporta prepared
statements — foi descartado.

O `main.go` também ganhou limite de pool (`FLAGFORGE_DB_MAX_CONNS`, default 5,
vida de 30 min): cada instância do Vercel abre seu próprio pool e o pooler tem
limite de conexões.

Alternativas descartadas:

- **Render free + Postgres do Render**: banco expira em 30 dias e é apagado
  depois de 14 de carência. Para um deploy de demonstração que precisa ficar de
  pé, não serve.
- **Render + Supabase** (deploy "clássico"): preserva cache e rate limit como
  processo único, mas exige clicar num Blueprint no dashboard e o serviço dorme
  após 15 min de qualquer jeito. O usuário escolheu Vercel, e o Vercel aceita a
  imagem como está.
- **Preset Go nativo do Vercel**: teria que virar um único handler HTTP; perderia
  o `ENTRYPOINT`, o binário de health e a paridade com o compose.
- **Neon no Marketplace do Vercel**: também serve, mas o card não pede integração
  e copiar uma string do Supabase é um passo manual a menos de acoplamento.

## Diagrama

```mermaid
flowchart TB
  subgraph GitHub
    R[repo flagforge] -->|push main| W[CI: job image]
    W -->|docker build -f Dockerfile.vercel| I[imagem ~20 MB]
    W -->|docker run + curl /healthz| S{200?}
    S -->|não| X[CI vermelho]
  end
  subgraph Vercel
    I --> F[Function container<br/>preset Container]
    F -->|PORT=8080| P[router HTTPS]
  end
  subgraph Supabase
    DB[(Postgres free<br/>Session pooler IPv4:5432)]
  end
  P -->|FLAGFORGE_DATABASE_URL| DB
  F -->|Migrate no boot| DB
  U[cliente] -->|GET /healthz| P
```

## Mudanças

- `Dockerfile.vercel` (novo): preset Container, só o servidor, `ENV PORT=8080`,
  `EXPOSE 8080`, `USER nonroot`, base distroless.
- `docs/deploy.md` (novo): passo a passo Supabase → Vercel, tabela de env vars,
  verificação com `curl`, seed, limitações e teardown.
- `cmd/server/main.go` + `config.go`: limite de pool (`FLAGFORGE_DB_MAX_CONNS`,
  default 5, idle 2, vida 30 min) para conviver com o pooler.
- `internal/httpapi/deploy_test.go` (novo): trava o contrato do
  `Dockerfile.vercel` (porta, nonroot, entrypoint, distroless) e da doc
  (env vars obrigatórias, Session pooler, pausa de 7 dias, stateless).
- `.github/workflows/ci.yml`: job `image` constrói a imagem de deploy, sobe o
  container e exige `/healthz` = 200.
- `README.md`: seção de deploy e link para `docs/deploy.md`.

## Trade-offs

- **stateless**: o Vercel roda o container como Function e escala a zero após
  ~5 min sem tráfego. O rate limit (FLAG-10) vira **por instância** e o cache
  + `/v1/revision` (FLAG-14) também. O código não mente, mas a garantia é mais
  fraca que no compose. Limite global exigiria Redis/Upstash — outro card.
- **cold start** de 1–3 s depois de dormir, incluindo conectar no Supabase.
- **Supabase free pausa após 7 dias ociosos**; restore é manual no dashboard.
- **Hobby não é para uso comercial** — ok para portfólio, não para cliente.
- **Docker Hub anônimo**: o build puxa `golang:1.25-alpine` e `distroless`; em
  rajada de builds pode esbarrar no rate limit do Hub.
- **Migração no boot**: cada novo container roda `Migrate` (idempotente). Custa
  alguns ms no cold start e evita um passo manual de deploy.

## Evidências

Local, com a imagem exata que o Vercel constrói:

```
docker build -f Dockerfile.vercel -t flagforge-vercel:test .   # ok, ~20 MB
docker run -e FLAGFORGE_API_KEYS=... -p 18080:8080             # distroless nonroot
GET  /healthz                                                  # {"status":"ok"} 200
POST /v1/projects/demo/flags (pricing-limit, segmento plan=pro) # 201
GET  .../pricing-limit/variation?segment=plan:pro              # variation 100
GET  .../pricing-limit/variation?segment=plan:free             # variation 10
```

Testes: `go test ./internal/httpapi` cobre `TestVercelDockerfileBuildsServer` e
`TestDeployDocCoversRequiredConfig`. CI: job `image` repete o smoke em cada PR.

## Em produção

**URL:** <https://flagforge-theta.vercel.app> · projeto Vercel `flagforge`
(team Hobby) · Postgres no Supabase (São Paulo, Session pooler `aws-1`).

Validação feita em 2026-12-13, contra a URL pública:

| Verificação | Resultado |
|---|---|
| `GET /healthz` | `{"status":"ok"}` 200 |
| `GET /v1/schema` (sem chave) | 200 |
| `GET /v1/projects/...` sem chave | 401 |
| regra de segmento `plan=pro` → 100 / `plan=free` → 10 | ok (crú e percent-encoded) |
| flag criada **antes** do redeploy | continua no banco (persistência real) |
| variações tipadas (`string`) | `"a"` |
| SDK TypeScript contra a API pública | `pro=100`, `free=10` |

Dois tropeços que viraram código:

1. **host do pooler**: o projeto está em São Paulo, mas o pooler é
   `aws-1-sa-east-1` (não `aws-0`). Com o host errado o Supabase responde
   `tenant/user not found` e o container morre no boot — o sintoma no Vercel é
   `500 FUNCTION_INVOCATION_FAILED`.
2. **bug de decodificação da query**: com a API no ar, a regra de segmento era
   ignorada porque `:` chega como `%3A` e o `parseContext` fazia split
   manual sem URL-decode. Corrigido no PR #17
   ([doc](2026-12-13-query-percent-encoding.md)); o teste que faltava (SDK real
   contra API real) agora existe.

## Próximos passos

- Se o uso crescer: Redis para rate limit global e plano pago para tirar a
  pausa do Supabase.
- Observabilidade no deploy (FLAG-19/20) e load test (FLAG-22) medem o ambiente
  real, não só o local.
