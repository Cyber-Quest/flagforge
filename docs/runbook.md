# Runbook — operação do flagforge

Guia para **outra pessoa** operar o serviço sem perguntar nada: rotacionar chave,
fazer rollback e mitigar incidente de flag. Cada comando é para colar; onde a
saída importa, ela está descrita.

> Regra de ouro: em incidente, **primeiro mitigar, depois investigar**. Desligar
> uma flag é reversível em segundos; um deploy ruim pode ficar no ar por minutos.

## Mapa (onde fica o quê)

| Peça | Produção | Local |
|---|---|---|
| API | `https://flagforge-theta.vercel.app` | `http://localhost:8080` |
| Deploy | Vercel → projeto `flagforge` → Deployments | `docker compose -p ff up -d --build` |
| Banco | Supabase (São Paulo) → projeto `flagforge` | container `postgres` |
| Métricas | `GET /metrics` (Prometheus) | `docker compose -p ff --profile obs up -d` |
| Traces | — (sem coletor em prod) | Jaeger em `localhost:16686` |
| Logs | Vercel → Logs (Runtime) | `docker compose -p ff logs api --tail 50` |

Acessos necessários: painel do Vercel (dono do projeto), painel do Supabase
(connection string e senha), e uma **API key com escopo `*`**.

Chaves de ambiente que a API lê (fonte: `cmd/server`):

| Variável | Sem ela |
|---|---|
| `FLAGFORGE_API_KEYS` | processo **não sobe** (erro na inicialização) |
| `FLAGFORGE_DATABASE_URL` | sobe em memória — dados somem no restart |
| `PORT` | Vercel roteia para 80 e a imagem nonroot não abre → 500 |
| `FLAGFORGE_RATE` / `FLAGFORGE_BURST` | default 60/s, rajada 120 |
| `FLAGFORGE_CACHE_TTL` | default 30s |
| `FLAGFORGE_OTEL_ENDPOINT` | tracing desligado |

## 1. Rotação de API key (sem downtime)

O keyring aceita **várias chaves ao mesmo tempo**, no formato
`label:escopos:chave` separadas por `;`, escopos separados por `,`
(ex.: `admin:*:chave1;leitor:read:chave2`). Isso permite rotação em duas fases.

> Cuidado: a chave em texto puro **não pode conter `:` nem `;`** (o parser usa
> esses separadores). Chave em hex (como as geradas abaixo) é segura.

**Fase 1 — adicionar a chave nova mantendo a antiga**

1. Gere a chave nova:

   ```bash
   node -e "console.log('admin2:*:ff_' + require('crypto').randomBytes(24).toString('hex'))"
   ```

2. Vercel → Settings → Environment Variables → `FLAGFORGE_API_KEYS`:
   cole a antiga **e** a nova, separadas por `;` — ex.:
   `admin:*:ff_bbbddd...;admin2:*:ff_nova...`
3. Deployments → ⋯ → **Redeploy** (variável só vale em deploy novo).
4. Espere `GET /healthz` responder 200 e teste **as duas** chaves:

   ```bash
   BASE=https://flagforge-theta.vercel.app
   curl -s -o /dev/null -w "antiga: %{http_code}\n" "$BASE/v1/projects/demo/flags" -H "Authorization: Bearer <CHAVE_ANTIGA>"
   curl -s -o /dev/null -w "nova:   %{http_code}\n" "$BASE/v1/projects/demo/flags" -H "Authorization: Bearer <CHAVE_NOVA>"
   # esperado: 200 nas duas
   ```

5. Aponte os clientes (SDKs, CI, scripts) para a chave nova. Confirme que não há
   mais uso da antiga antes da fase 2 (veja `actor` na trilha de auditoria).

**Fase 2 — remover a chave antiga**

6. Edite `FLAGFORGE_API_KEYS` deixando **só** a nova → Redeploy → `/healthz` 200.
7. Confirme que a antiga foi recusada:

   ```bash
   curl -s -o /dev/null -w "antiga agora: %{http_code}\n" "$BASE/v1/projects/demo/flags" -H "Authorization: Bearer <CHAVE_ANTIGA>"
   # esperado: 401
   ```

**Quem usou qual chave**: `GET /v1/audit` registra o `actor` (rótulo da chave) de
cada escrita. Use para decidir se a antiga ainda está em uso.

## 2. Rollback

### 2.1 Produção (Vercel)

O Vercel guarda todos os deploys; rollback **não precisa de build**.

1. Vercel → projeto `flagforge` → **Deployments**.
2. Encontre o deploy bom (o anterior ao incidente).
3. Menu **⋯ → Promote to Production** (ou **Instant Rollback**).
4. Verifique:

   ```bash
   BASE=https://flagforge-theta.vercel.app
   curl -s "$BASE/healthz"                       # {"status":"ok"}
   curl -s "$BASE/v1/schema" | head -c 80        # contrato público
   curl -s "$BASE/v1/revision" -H "Authorization: Bearer <CHAVE>"   # revision responde
   ```

   Se `/healthz` continuar 500, o problema **não é o código** (provavelmente
   banco ou variável de ambiente) — vá para a seção 3.

**Sobre o banco no rollback**: o servidor roda as migrações no boot e todas as
migrações atuais são aditivas (`CREATE TABLE IF NOT EXISTS`). Voltar uma versão
do app **não** desfaz schema, e a versão antiga funciona no schema novo. Quando
existir migração destrutiva, o rollback exige backup antes — o runbook deve ser
atualizado no mesmo PR da migração.

**Atenção ao alvo**: rollback é regressão de comportamento também. Um alvo
anterior ao PR #17 (fix de `%3A` na query) faz a avaliação com segmento voltar a
ignorar a regra — o sintoma é `enabled:true` com `variation` = default. Confira
sempre com o teste da seção 3, passo 3:

```bash
curl -s "$BASE/v1/projects/<projeto>/flags/<flag>/variation?user=teste&segment=plan%3Apro" -H "Authorization: Bearer $KEY"
```

Se voltar o default, o alvo do rollback é antigo demais: escolha um deploy entre
o fix e o incidente.

### 2.2 Local (compose)

```bash
git log --oneline -5            # escolha o commit bom
git switch --detach <commit>    # ou: git revert <commit-ruim> && git push
docker compose -p ff up -d --build api
docker compose -p ff logs api --tail 20
curl -s http://localhost:8080/healthz    # {"status":"ok"}
```

Voltar para a `main`:

```bash
git switch main && git pull --ff-only
docker compose -p ff up -d --build api
```

## 3. Incidente de flag (avaliação errada)

Sintoma: feature nova aparece para quem não devia, ou não aparece para quem
devia. **A mitigação é a flag, não o deploy.**

1. **Desligar a flag** (kill switch — vence rollout e segmento):

   ```bash
   BASE=https://flagforge-theta.vercel.app
   KEY=<chave com escopo write>

   curl -s -X PATCH "$BASE/v1/projects/<projeto>/flags/<flag>" \
     -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
     -d '{"enabled":false}'
   ```

2. **Confirmar a mitigação** (o cache local pode levar até `FLAGFORGE_CACHE_TTL`,
   ­default 30 s; a escrita invalida o cache da instância que atendeu, então
   espere e teste):

   ```bash
   curl -s "$BASE/v1/projects/<projeto>/flags/<flag>/variation?user=teste" \
     -H "Authorization: Bearer $KEY"
   # esperado: {"enabled":false,...}
   ```

3. **Corrigir** a regra (rollout/segmento) com `PATCH`, testando com dois
   contextos antes de religar:

   ```bash
   curl -s "$BASE/v1/projects/<projeto>/flags/<flag>/variation?user=teste&segment=plan%3Apro" -H "Authorization: Bearer $KEY"
   curl -s "$BASE/v1/projects/<projeto>/flags/<flag>/variation?user=teste&segment=plan%3Afree" -H "Authorization: Bearer $KEY"
   ```

   > O `segment` precisa ir percent-encoded (`plan%3Apro`) ou o valor é
   > descartado — foi um bug real (PR #17). Ambos os formatos funcionam hoje.

4. **Registrar**: `GET /v1/audit` mostra quem mudou o quê e quando. Anote o
   horário e o que foi feito.

### Se for o banco ou o processo

| Sintoma | Diagnóstico | Ação |
|---|---|---|
| `/healthz` 500 `FUNCTION_INVOCATION_FAILED` | container morreu no boot | Vercel → Logs: linha `flagforge: …` diz o motivo (env var ou `migração:`) |
| `tenant/user … not found` no log | `FLAGFORGE_DATABASE_URL` com host/região errados (pooler `aws-1`, não `aws-0`) | copiar a string do **Session pooler** de novo e redeploy |
| Supabase pausado (7 dias ocioso) | dashboard do Supabase mostra "Paused" | botão **Restore** |
| Log 3F000 schema "pg_pgrst_no_exposed_schemas" does not exist no Supabase | PostgREST tentando recarregar schema com a Data API desligada | não afeta o serviço; desligar a Data API em Settings → API (o flagforge usa pgx direto) |
| 429 em massa | rate limit por instância | subir `FLAGFORGE_BURST`/`FLAGFORGE_RATE` (é por instância no Vercel) |

## 4. Incidente de disponibilidade (API fora)

1. `curl -s -o /dev/null -w "%{http_code}\n" $BASE/healthz` — 200? então é
   problema de uma rota, não do serviço.
2. Vercel → Logs → filtrar por `flagforge:`.
3. Suspeitas em ordem: variável de ambiente alterada, banco pausado/fora,
   deploy ruim (→ rollback, seção 2.1).
4. SDKs com fallback continuam servindo o último snapshot; clientes que não usam
   SDK recebem erro — comunique.

## 5. Depois do incidente

- Preencher uma linha em `docs/updates/` com data, sintoma, mitigação e causa.
- Se o incidente nasceu de uma mudança, abrir card com o teste que teria pegado
  (foi assim que nasceu o PR #17: um teste de integração SDK × API).
- Revisar este runbook: se você precisou perguntar algo, o runbook falhou.

## Treino executado (2026-12-13)

Para o DoD "outra pessoa executa o rollback seguindo só o runbook", os dois
procedimentos locais foram executados na ordem escrita (saídas reais):

**Rotação de chave**

```
fase 1 (antiga + nova no keyring)
  antiga: 200
  nova:   200
fase 2 (só a nova)
  antiga: 401
  nova:   200
```

**Rollback**

```
estado atual (main)          healthz=200  metrics=200
alvo do rollback (5cc7904)   healthz=200  metrics=404 (rota ainda não existia)
                             variation plan=pro = 100 (comportamento preservado)
volta para main              healthz=200  metrics=200
```

**Lição do treino**: um alvo mais antigo (2 commits atrás, antes do PR #17)
reintroduziu o bug de `%3A` na query — `variation` voltou `10` (default) mesmo
com `enabled:true`. É exatamente por isso que o passo de verificação da seção 3
faz parte do rollback: rollback sem verificação é troca de incidente.
