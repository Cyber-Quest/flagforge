# Atualização — Linha de base: quanto custa mudar comportamento hoje

- **Card:** FLAG-26 — E5.2 — Medir a linha de base (tempo de rollback, flags em código)
- **Data:** 2026-12-13
- **Branch:** `feat/flag-26-linha-de-base`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/24
- **Merge:** 22be728 (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

O E5 vai migrar uma flag real de um parceiro. Antes de migrar, o card exige
números **antes** — sem eles, "ficou mais rápido" é opinião.

Linha de base = como o comportamento muda hoje, sem feature flag: variável de
ambiente, condicional no código, PR, build, deploy. Medido no próprio flagforge
(mesmo tipo de mudança: ligar/desligar um comportamento) e no deploy público.

## Método

Todas as medições foram executadas em 2026-12-13, na mesma máquina
(Intel i3-9350KF, 4 vCPU, Docker Desktop no Windows) e no deploy
<https://flagforge-theta.vercel.app>. Cada número tem o comando ao lado.

## Resultados

| # | Métrica | Valor medido | Fonte |
|---|---|---|---|
| 1 | **Mudar comportamento por flag (kill switch)** | **1,18 s** até o efeito (PATCH 0,82 s + próxima avaliação) | `PATCH /v1/projects/demo/flags/baseline-switch` com `ifVersion`; variação lida em loop de 100 ms |
| 2 | **Mudar comportamento por código (rollback local)** | **26,7 s** até `/healthz` 200 na versão anterior | `git switch --detach 6b02472` + `docker compose -p ff up -d --build api` + poll do healthz |
| 3 | **Roll forward local** (volta para `main`) | **33,9 s** | mesmo procedimento, no sentido contrário |
| 4 | **Deploy automático no Vercel** | **entre 30 s e 60 s** até a mudança aparecer | ao mergear o PR #17: poll de 30 s ainda via o comportamento antigo, o seguinte já via o novo |
| 5 | **Flags em código** (comportamento por env var) | **9 pontos** | `grep os.Getenv` + helper `envInt`: `PORT`, `FLAGFORGE_API_KEYS`, `FLAGFORGE_CACHE_TTL`, `FLAGFORGE_DATABASE_URL`, `FLAGFORGE_OTEL_ENDPOINT`, `FLAGFORGE_OTEL_SAMPLE`, `FLAGFORGE_RATE`, `FLAGFORGE_BURST`, `FLAGFORGE_DB_MAX_CONNS` |

Comandos da métrica 5:

```bash
grep -rn "os.Getenv" cmd/server internal | wc -l     # 8 call sites
grep -rn "envInt(" cmd/server                        # 3 usos (rate, burst, maxconns)
```

Comandos das métricas 1–4 (resumo):

```bash
# 1. kill switch
curl -s -X PATCH "$BASE/v1/projects/demo/flags/baseline-switch" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"enabled":false,"ifVersion":2}'          # 200 em 0,82 s
# efeito: próxima avaliação já responde enabled=false (1,18 s no total)

# 2/3. rollback e roll forward locais
git switch --detach <commit> && docker compose -p ff up -d --build api
# cronômetro até curl /healthz = 200

# 4. deploy
git push   # e poll do endpoint até o comportamento novo aparecer
```

## Diagrama

```mermaid
flowchart LR
  subgraph hoje["Hoje (sem flag): mudar = deploy"]
    A1[decidir] --> A2[PR + review] --> A3[build] --> A4[deploy]
    A4 --> A5["26,7 s local<br/>30–60 s Vercel"]
  end
  subgraph comflag["Com flag (FLAG-26 baseline = 1,18 s)"]
    B1[decidir] --> B2["PATCH /flags<br/>ifVersion"] --> B3["efeito na avaliação<br/>1,18 s"]
  end
  A5 -.->|"custo de reverter"| R[rollback: 26,7 s local<br/>promote no Vercel]
  B3 -.->|"custo de reverter"| B2
```

## O que os números dizem

- Mudar comportamento por flag é **~22× mais rápido** que o ciclo local de
  rollback e ~30–50× mais rápido que o deploy automático do Vercel.
- O **rollback é o caminho caro** hoje: 26,7 s local (reconstruir imagem) e, no
  Vercel, depende de promote no painel. Com flag, reverter é o mesmo PATCH.
- **9 pontos de configuração por env var** é o estoque de "flags em código"
  deste projeto: cada um exige PR + deploy para mudar, e nenhum tem histórico de
  quem mudou ou por quê (a auditoria do flagforge só existe para flags).

## Trade-offs e limitações da medição

- O kill switch mede a instância que atendeu a escrita; no Vercel o cache é por
  instância e o TTL é 30 s — a pior cauda possível é ~30 s, não 1,18 s. O número
  é o caminho comum, não o pior caso.
- O rollback local beneficia do cache de build do Docker (build de 2,9 s); sem
  cache, o número é maior.
- **Não medido**: tempo de `Promote to Production` no Vercel (sem acesso ao
  painel pelo agente) e tempo de detecção de incidente (depende de monitoração
  real, que ainda não existe em produção).
- A métrica "flags em código" conta pontos de configuração por env var; não
  conta condicionais de negócio hardcoded (`if plano == "pro"`), que seriam
  candidatas naturais à migração.

## Mudanças

- `docs/updates/2026-12-13-linha-de-base.md` (esta doc).
- `docs/e5/linha-de-base.md`: versão de referência para o parceiro (o que
  coletamos e o que vamos comparar depois).

## Próximos passos

- FLAG-25 (design partner) é o desbloqueio: sem parceiro, não há flag real para
  migrar nem "depois" para comparar.
- Quando houver parceiro, FLAG-27 mede estes mesmos cinco números no projeto
  dele e compara.
