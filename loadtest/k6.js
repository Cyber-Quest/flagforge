// Load test do flagforge (FLAG-22).
//
// Cenário: taxa CONSTANTE de 200 req/s por 30 s no caminho quente de avaliação.
// Taxa constante (constant-arrival-rate) é o cenário honesto: com VUs fixas, o
// gerador se adapta à lentidão do servidor e o p95 mente.
//
// Rodar (com a API em rede do compose, sem rate limit atrapalhando):
//
//	docker run --rm --network ff_flagforge \
//	  -e BASE_URL=http://ff-loadtest-api:8080 \
//	  -e API_KEY=sk_load_0123456789abcdef \
//	  -v "$PWD/loadtest:/scripts" grafana/k6:latest run /scripts/k6.js
//
// A API aceita FLAGFORGE_RATE/FLAGFORGE_BURST; para o teste use valores altos,
// senão 200 rps batem no token bucket (429) e medem o limite, não a avaliação.

import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE_URL || 'http://localhost:8080';
const KEY = __ENV.API_KEY || 'sk_dev_admin_0123456789abcdef';
const PROJECT = __ENV.PROJECT || 'loadtest';

export const options = {
  scenarios: {
    avaliacao: {
      executor: 'constant-arrival-rate',
      rate: 200,
      timeUnit: '1s',
      duration: '30s',
      preAllocatedVUs: 100,
      maxVUs: 400,
    },
  },
  thresholds: {
    // Cauda: 200 rps não pode degradar a experiência de avaliação.
    http_req_failed: ['rate<0.01'],
    'http_req_duration{scenario:avaliacao}': ['p(95)<100', 'p(99)<200'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

export function setup() {
  const body = JSON.stringify({
    key: 'pricing-limit',
    kind: 'number',
    enabled: true,
    rollout: 100,
    default: 10,
    segments: [{ match: { plan: 'pro' }, enabled: true, value: 100 }],
  });
  const res = http.post(`${BASE}/v1/projects/${PROJECT}/flags`, body, {
    headers: { Authorization: `Bearer ${KEY}`, 'Content-Type': 'application/json' },
  });
  // 201 na primeira execução, 409 quando a flag já existe — os dois são ok.
  if (res.status !== 201 && res.status !== 409) {
    throw new Error(`setup falhou: ${res.status} ${res.body}`);
  }
}

export default function () {
  const res = http.get(
    `${BASE}/v1/projects/${PROJECT}/flags/pricing-limit/variation?user=user-${__VU}-${__ITER}&segment=plan%3Apro`,
    { headers: { Authorization: `Bearer ${KEY}` } },
  );
  check(res, {
    'status 200': (r) => r.status === 200,
    'regra de segmento aplicada': (r) => r.status === 200 && r.json('variation') === 100,
  });
}
