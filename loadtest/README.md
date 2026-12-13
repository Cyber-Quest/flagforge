# Load test (k6)

Cenário do FLAG-22: **taxa constante de 200 req/s por 30 s** no caminho quente de
avaliação, com regra de segmento (o caso mais caro do motor).

Usar `constant-arrival-rate` (e não VUs fixas) é o ponto do teste: com VUs fixas
o gerador desacelera junto com o servidor e o p95 mente. Aqui a taxa é imposta.

## Rodar

O teste precisa de taxa de requisição alta na API, senão os 200 rps batem no
token bucket (`429`) e medem o limite, não a avaliação.

```bash
# 1. stack de apoio
docker compose -p ff up -d postgres api

# 2. API dedicada ao teste, com rate limit alto
docker run -d --name ff-loadtest-api --network ff_flagforge -p 18082:8080 \
  -e FLAGFORGE_API_KEYS="load:*:sk_load_0123456789abcdef" \
  -e FLAGFORGE_DATABASE_URL="postgres://postgres:ff_dev@172.28.0.10:5432/flagforge?sslmode=disable" \
  -e FLAGFORGE_RATE=100000 -e FLAGFORGE_BURST=100000 \
  ff-api:latest

# 3. k6 na mesma rede
docker run --rm --network ff_flagforge \
  -e BASE_URL=http://ff-loadtest-api:8080 \
  -e API_KEY=sk_load_0123456789abcdef \
  -v "$PWD/loadtest:/scripts" grafana/k6:latest run /scripts/k6.js

# 4. limpar
docker rm -f ff-loadtest-api
```

O `setup()` cria a flag `loadtest/pricing-limit` (aceita `201` e `409`), e cada
iteração valida `status 200` **e** `variation === 100` — carga que devolve
resposta errada não passa.

Thresholds (falham o job se estourar): `p(95) < 100 ms`, `p(99) < 200 ms`,
`http_req_failed < 1%`.

## Resultado medido (2026-12-13)

Máquina: Intel i3-9350KF (4 vCPU), Docker Desktop no Windows. k6, API e Postgres
na mesma máquina — números de referência, não de infraestrutura de produção.

| Métrica | Valor |
|---|---|
| Taxa | **200,0 req/s** (6.002 requisições em 30 s) |
| p50 | **354 µs** |
| p90 | 487 µs |
| p95 | **577 µs** |
| p99 | **1,16 ms** |
| máximo | 10,2 ms |
| falhas | **0%** |
| checks | 12.002/12.002 (status 200 + segmento aplicado) |

## Interpretando

- p99 de 1,16 ms com 200 rps significa que o cache (FLAG-14) e o avaliador
  (FLAG-5) não são o gargalo nessa faixa; a latência é dominada por rede/HTTP.
- O `max` de 10,2 ms é a cauda de agendamento do Docker Desktop, não do código.
- Para achar o joelho da curva, suba a taxa (`rate`) em passos de 200 até o p99
  dobrar; o número do joelho pertence ao ambiente, não é universal.
