# E5 — Linha de base (metodologia para o parceiro)

Versão de referência da medição do FLAG-26 para repetir no projeto do parceiro.
Mesmos comandos, mesmos números, para o "antes/depois" ser comparável.

## Números a medir

| # | Métrica | Como medir |
|---|---|---|
| 1 | Tempo de mudar/desligar comportamento | cronômetro do PATCH (ou do deploy, no processo atual) até a próxima avaliação refletir |
| 2 | Tempo de reverter | do "decidimos reverter" ao comportamento antigo no ar |
| 3 | Flags em código | `grep -rn "os.Getenv\|process.env\|ENV\[" . \| wc -l` + condicionais de negócio hardcoded |
| 4 | Quem mudou | existe registro? onde? |
| 5 | Incidentes por mês por flag sem dono | contar no tracker do parceiro |

## Referência medida no flagforge (2026-12-13)

| Métrica | Valor |
|---|---|
| Mudar por flag (kill switch) | 1,18 s |
| Rollback local (rebuild) | 26,7 s |
| Roll forward local | 33,9 s |
| Deploy automático no Vercel | 30–60 s |
| Flags em código (env var) | 9 pontos |

## Regras de honestidade da medição

- Medir no **ambiente do parceiro**, não no demo.
- Registrar o comando junto do número (sem comando, o número não vale).
- Reportar pior caso quando existir (ex.: cache TTL 30 s em instância diferente).
- O que não foi medido fica marcado como não medido, não como zero.
