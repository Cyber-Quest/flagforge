# Deploy público — Vercel (container) + Supabase (Postgres)

Este é o caminho para colocar a API no ar sem cartão de crédito e sem
reescrever nada: a imagem já existente roda como Function no Vercel e o banco
fica no Supabase.

```mermaid
flowchart LR
  U[cliente / curl / SDK] -->|HTTPS| V[Vercel<br/>Function container]
  V -->|imagem| D[Dockerfile.vercel<br/>distroless nonroot]
  V -->|FLAGFORGE_DATABASE_URL| S[(Supabase Postgres<br/>Session pooler IPv4)]
  V -->|/healthz| H[healthcheck público]
  G[GitHub: Cyber-Quest/flagforge] -->|push| V
```

## O que o card aceita como pronto

- `curl https://&lt;projeto&gt;.vercel.app/healthz` → `{"status":"ok"}`
- uma flag criada via API sobrevive a redeploy/restart (dados no Postgres)
- avaliação com regra de segmento responde o valor certo

## Pré-requisitos

- Conta GitHub (o repo é público).
- Conta no [Supabase](https://supabase.com) — free, **sem cartão**.
- Conta no [Vercel](https://vercel.com) — Hobby, **sem cartão** (uso não
  comercial; projeto de portfólio se enquadra).

## Passo 1 — Postgres no Supabase

1. **New project**: nome `flagforge`, região **South America (São Paulo)**,
   senha forte do banco (guarde-a).
2. Espere o provisionamento (~2 min).
3. **Connect** (no topo do dashboard) → aba **Connection string** → escolha
   **Session pooler**.

   > **Por que Session pooler e não Direct connection**: a conexão direta do
   > Supabase é **IPv6-only** e a saída de rede do Vercel é IPv4. O Session
   > pooler escuta em IPv4 (`aws-0-<região>.pooler.supabase.com:5432`) e aceita
   > o protocolo normal do Postgres, então o pgx funciona sem mudar nada.
   > Evite o *Transaction pooler* (porta 6543): ele não suporta prepared
   > statements, que é o padrão do pgx.

4. A string fica assim (a senha é a do passo 1):

   ```
   postgresql://postgres.<ref>:<SENHA>@aws-0-sa-east-1.pooler.supabase.com:5432/postgres?sslmode=require
   ```

   Mantenha o `?sslmode=require`.

5. Aplique as migrações: **não faça nada**. O servidor roda `Migrate` no boot
   (`cmd/server/main.go`), então a primeira requisição cria as tabelas.

Projeto free do Supabase **pausa após ~7 dias sem atividade**. Algumas
requisições por dia mantêm vivo; se pausar, o dashboard tem o botão *Restore*.

## Passo 2 — Vercel

1. **Add New → Project → Import Git Repository** → `Cyber-Quest/flagforge`.
2. O Vercel detecta o preset **Container** por causa do `Dockerfile.vercel`
   na raiz (sem ele, o `go.mod` faria o Vercel escolher o preset Go, que não
   serve: o projeto tem dois binários e um entrypoint próprio). Confirme que o
   *Framework Preset* está como **Container**.
3. Defina `PORT=8080` nas variáveis de ambiente do projeto. O router do Vercel
   encaminha para `$PORT` (padrão 80) e a imagem roda como nonroot, então 80
   retornaria 500 na subida.
4. **Environment Variables** (Production, e marque também Preview se quiser):

   | Variável | Valor | Obrigatória |
   |---|---|---|
   | `PORT` | `8080` | sim — o router do Vercel usa este valor, e a imagem nonroot não abre a 80 |   | `FLAGFORGE_API_KEYS` | `admin:*:<chave-forte>` | sim — sem ela o processo sai com erro |
   | `FLAGFORGE_DATABASE_URL` | string do Session pooler (passo 1) | sim — sem ela os dados ficam em memória e somem no restart |
   | `FLAGFORGE_RATE` | `60` | não (default 60 req/s por chave) |
   | `FLAGFORGE_BURST` | `120` | não (default 120) |
   | `FLAGFORGE_CACHE_TTL` | `30s` | não (default 30s) |
   | `FLAGFORGE_DB_MAX_CONNS` | `5` | não (default 5, ver trade-offs) |

   Gere a chave com:

   ```bash
   node -e "console.log('admin:*:' + require('crypto').randomBytes(32).toString('hex'))"
   ```

   Formato do keyring: `label:escopos:chave`, separados por `;` — ex.:
   `admin:*:abc123;reader:read:def456`.

5. **Deploy**. O build usa o `Dockerfile.vercel` (~2–4 min).

## Passo 3 — Verificar

```bash
BASE=https://<projeto>.vercel.app
KEY=<a chave do passo 2>

curl -s $BASE/healthz            # {"status":"ok"}
curl -s $BASE/v1/schema | head   # contrato público, sem chave
```

Criar a flag de demonstração e avaliar (mesmo caminho do `scripts/seed.go`):

```bash
curl -s -X POST $BASE/v1/projects/demo/flags \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"key":"pricing-limit","kind":"number","enabled":true,"rollout":100,
       "default":10,"segments":[{"match":{"plan":"pro"},"enabled":true,"value":100}]}'

curl -s "$BASE/v1/projects/demo/flags/pricing-limit/variation?user=alice&segment=plan:pro"
# {"key":"pricing-limit","enabled":true,"variation":100}
```

O PC de casa pode rodar o seed inteiro apontando para o deploy:

```bash
FLAGFORGE_URL=$BASE FLAGFORGE_KEY=$KEY FLAGFORGE_PROJECT=demo go run ./scripts/seed.go
```

## Persistência (o teste que importa)

Crie uma flag, faça um redeploy (ou espere o container escalar a zero) e leia de
volta. Se voltar, o Postgres está no caminho — o container não guarda nada.

## Limitações conhecidas deste deploy

- **stateless**: o Vercel roda o container como Function e escala a zero após
  ~5 min sem tráfego. Consequências:
  - **rate limit (FLAG-10) é por instância**, não global. Com N instâncias
    quentes, o teto efetivo é N × `FLAGFORGE_BURST`. Para limite global seria
    preciso Redis/Upstash — fora do escopo deste card.
  - **cache (FLAG-14) e `/v1/revision` são por instância**: a revision muda
    quando o cache local recarrega, não é um relógio global. O SDK funciona
    (fallback + polling), mas a garantia de "20 avaliações = 1 query" vale por
    instância.
- **cold start**: primeira requisição depois de dormir paga o boot do container
  + conexão com o Supabase (tipicamente 1–3 s).
- **Supabase free pausa após 7 dias ocioso** (restore manual no dashboard).
- **Hobby é não comercial**; para uso comercial é preciso plano pago no Vercel.
- **imagens base vêm do Docker Hub**; rajadas de builds podem esbarrar no rate
  limit anônimo do Hub. Se acontecer, refaça o deploy.

## Custos

Nesta configuração: **US$ 0**. Se o uso crescer, o primeiro gargalo é o Supabase
(500 MB) e depois o Vercel (Active CPU).

## Teardown

Dashboard do Vercel → Project → Settings → Delete. Supabase → Project Settings
→ Pause/Delete. Nada fica cobrando.
