# E5 — Plano de migração e acompanhamento (FLAG-27)

Uma flag, duas semanas, números antes e depois. Nada de migrar 10 flags.

## Antes da migração (dia 0)

1. **Baseline no projeto do parceiro** — os mesmos números do
   [linha-de-base](linha-de-base.md), medidos com o time dele:
   - tempo para mudar/desligar comportamento hoje;
   - número de flags em código (env var / condicional hardcoded);
   - incidentes por mês causados por flag sem dono.
2. **Escolher a flag** — critérios: tem dono, é lida em produção, o risco de
   mexer é real. Evitar flag morta (não gera dado).
3. **Registrar o estado atual** — onde a flag está hoje, quem usa, como é
   revertida.

## Migração (dia 0)

```bash
KEY=<chave com escopo write>
BASE=https://<deploy-do-parceiro>

curl -s -X POST "$BASE/v1/projects/<projeto>/flags" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"key":"<flag>","kind":"bool","enabled":false,"rollout":0}'
```

Regra de ouro: **entrar desligada** e ligar depois de validar a avaliação.
Nunca migrar já ligada — o primeiro teste é a avaliação, não o comportamento.

Depois, no código do parceiro, trocar a leitura de env var pela avaliação:

```go
on := client.Bool(ctx, "<flag>", engine.Context{UserID: userID})
```

## Acompanhamento (14 dias)

Diário (2 min): avaliações, mudanças feitas, incidentes, dúvidas do time.
Semanal: conversa de 15 min com o parceiro — o que incomodou, o que faltou.

Tabela de acompanhamento:

| Dia | Mudanças de flag | Incidentes | Tempo de reverter | Nota do parceiro |
|---|---|---|---|---|
| 1 | | | | |
| … | | | | |
| 14 | | | | |

## Depois (dia 14)

1. Repetir a baseline **no ambiente do parceiro** com os mesmos comandos.
2. Comparar: tempo de mudança, tempo de reverter, flags em código removidas.
3. Escrever o relatório antes/depois com o número e a fonte de cada linha.

## Critério de "sem incidente causado pela migração"

- Nenhum comportamento mudou sem intenção (o padrão é entrar desligada).
- Toda mudança de flag tem registro na auditoria (`GET /v1/audit`).
- Se algo quebrar, o rollback é `PATCH {"enabled":false}` — e isso entra no
  relatório como aprendizado, não como sucesso escondido.
