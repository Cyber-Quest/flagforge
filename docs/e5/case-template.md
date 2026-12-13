# E5 — Template do case (FLAG-28)

Preenchido **só depois** das duas semanas. O critério é: alguém de fora entende o
ganho sem perguntar nada.

```markdown
# Case: <projeto> — feature flags em <contexto>

## Problema
<O que doía. Um exemplo concreto, com data. Sem adjetivo: "levamos 40 min para
desligar o checkout" vale mais que "processo lento".>

## Antes (baseline)
| Métrica | Valor | Como foi medido |
|---|---|---|
| Mudar/desligar comportamento | | |
| Reverter | | |
| Flags em código | | |

## Decisão
<Por que flagforge e não LaunchDarkly/Unleash/env var. O que foi descartado e
por quê.>

## Migração
<Uma flag, como entrou (desligada), o que mudou no código, quanto tempo levou.>

## Depois (14 dias)
| Métrica | Antes | Depois | Variação |
|---|---|---|---|
| Mudar/desligar | | | |
| Reverter | | | |
| Flags em código | | | |
| Incidentes por flag | | | |

## Trade-offs
<O que piorou ou continua ruim: cache por instância, latência da avaliação,
dependência de um serviço a mais, o que o time sentiu falta.>

## Números com fonte
<Comando e saída de cada linha. Número sem fonte não entra.>

## Citação do parceiro
<Uma frase dele, literal, sobre o que mudou no dia a dia.>
```

## Regras

- Nenhum número estimado: se não mediu, não entra.
- Trade-off é obrigatório — case sem trade-off é anúncio.
- Citar o PR da migração e o link do deploy, para o leitor verificar.
