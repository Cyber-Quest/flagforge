# E5 — Kit de design partner (FLAG-25)

Objetivo do E5: provar uso real, não potencial. Isso exige **uma pessoa de fora**
usando o flagforge por duas semanas. Este kit é o que dá para preparar antes de
achar essa pessoa.

## Perfil do parceiro

- Um time pequeno (2–15 devs) que **já usa** `if`/env var para ligar e desligar
  comportamento em produção.
- Tem pelo menos **1 flag que alguém tem medo de mexer** (o sintoma clássico:
  "não sabe quem ligou, não sabe se pode desligar").
- Consegue dar 30 min de conversa e 2 semanas de uso, sem burocracia de compra.
- Não precisa ser cliente: pode ser um projeto open source ativo ou um time
  interno.

## Mensagem de abordagem (curta, sem venda)

> Oi, [nome]. Estou validando uma ferramenta de feature flags em Go (open source,
> self-hosted, também roda no Vercel). Não estou vendendo nada: quero medir
> quanto tempo o seu time perde hoje para mudar/desligar um comportamento em
> produção. Você tem 20 minutos essa semana? Se fizer sentido, a gente migra
> **uma** flag sua e eu acompanho duas semanas.

## Roteiro da conversa (20–30 min)

1. **Contexto** — o que o produto faz, quantos deploys por semana, quem decide
   o que vai para produção.
2. **Dor** — peça um exemplo concreto da última vez que precisaram desligar algo
   rápido:
   - Quanto tempo levou do "descobrimos o problema" ao "está desligado"?
   - Foi por deploy, por configuração ou por banco de dados?
   - Quem sabia que aquilo estava ligado? Onde estava registrado?
3. **Processo atual** — como uma flag nasce hoje (env var? tabela? condicional?),
   quem aprova, como é removida depois.
4. **Frequência** — quantas vezes por mês isso acontece? Quantas flags estão
   vivas hoje?
5. **Fechamento** — propor a migração de uma flag: qual seria, o que mediríamos
   antes/depois, e o que ele ganha (resposta: histórico de quem mudou + reverter
   em segundos).

## Registro da conversa (`docs/partner.md`)

O card pede que dor, processo atual e frequência fiquem documentados. O arquivo
`docs/e5/partner.md` tem o template; preencher no mesmo dia da conversa, com
citações curtas (não paráfrase bonita).

## Critério de "parceiro conseguido"

- Uma pessoa nomeada, com projeto e uma flag candidata definida.
- Aceite explícito das duas semanas de acompanhamento.
- Baseline combinada: qual número ele quer ver mudar (tempo de rollback, número
  de flags em código, incidentes por mês).

Sem esses três itens, o card continua em To Do — não em Done "quase lá".
