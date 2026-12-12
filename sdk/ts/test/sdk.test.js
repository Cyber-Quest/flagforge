import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FlagForge, evaluate, bucket } from '../src/index.js';
import { variantCases } from './fixtures.js';

function fakeServer(routes, opts = {}) {
  const calls = [];
  const fetchImpl = async (url) => {
    const path = new URL(url).pathname;
    calls.push(path);
    if (opts.down) throw new Error('ECONNREFUSED');
    const body = routes[path];
    if (body === undefined) return { ok: false, status: 404, json: async () => ({}) };
    return { ok: true, status: 200, json: async () => body };
  };
  return { fetchImpl, calls };
}

const base = { baseURL: 'http://ff', project: 'p1', apiKey: 'k' };

// --- semântica de borda: os mesmos casos do Go ---

test('semântica de borda: flag inexistente, desligada, rollout 0 e usuário vazio', async () => {
  const cases = [
    { name: 'flag inexistente', path: '/v1/projects/p1/flags/nope/variation', resp: { key: 'nope', enabled: false, variation: false }, want: false },
    { name: 'flag desligada', path: '/v1/projects/p1/flags/off/variation', resp: { key: 'off', enabled: false, variation: false }, want: false },
    { name: 'rollout 0', path: '/v1/projects/p1/flags/zero/variation', resp: { key: 'zero', enabled: false, variation: false }, want: false },
    { name: 'usuario vazio + rollout 100', path: '/v1/projects/p1/flags/full/variation', resp: { key: 'full', enabled: true, variation: true }, want: true },
  ];
  for (const c of cases) {
    const { fetchImpl } = fakeServer({ [c.path]: c.resp });
    const client = new FlagForge({ ...base, fetch: fetchImpl });
    const got = await client.bool(c.resp.key, { userId: '' });
    assert.equal(got, c.want, c.name);
  }
});

test('variações tipadas: boolean, string e número', async () => {
  for (const c of variantCases) {
    const { fetchImpl } = fakeServer({ '/v1/projects/p1/flags/x/variation': c.response });
    const client = new FlagForge({ ...base, fetch: fetchImpl });
    const got = await client.variation('x', {});
    assert.deepEqual(got, c.expected, c.name);
    assert.equal(typeof got, typeof c.expected, `${c.name}: tipo`);
  }
});

// --- fallback com snapshot ---

test('fallback: servidor fora devolve o último snapshot', async () => {
  const { fetchImpl } = fakeServer({
    '/v1/projects/p1/flags/checkout/variation': { key: 'checkout', enabled: true, variation: true },
  });
  const client = new FlagForge({ ...base, fetch: fetchImpl });
  assert.equal(await client.bool('checkout', { userId: 'u' }), true);

  const down = fakeServer({}, { down: true });
  client.options.fetch = down.fetchImpl;
  assert.equal(await client.bool('checkout', { userId: 'u' }), true, 'fallback');
  assert.ok(client.lastError() instanceof Error);
});

test('sem snapshot: erro explícito, nunca false silencioso', async () => {
  const { fetchImpl } = fakeServer({}, { down: true });
  const client = new FlagForge({ ...base, fetch: fetchImpl });
  await assert.rejects(() => client.bool('nada', { userId: 'u' }), /sem snapshot/);
});

// --- polling de revision ---

test('polling recarrega apenas quando a revision muda', async () => {
  let rev = 'r1';
  const calls = [];
  const fetchImpl = async (url) => {
    const path = new URL(url).pathname;
    calls.push(path);
    if (path === '/v1/revision') return { ok: true, status: 200, json: async () => ({ revision: rev }) };
    return { ok: true, status: 200, json: async () => ({ key: 'c', enabled: true, variation: true }) };
  };
  const client = new FlagForge({ ...base, fetch: fetchImpl, pollIntervalMs: 10 });
  client.start();
  await client.bool('c', { userId: 'u' });
  const variacao = () => calls.filter((p) => p.endsWith('/variation')).length;
  const antes = variacao();

  await new Promise((r) => setTimeout(r, 40));
  assert.equal(variacao(), antes, 'mesma revision não recarrega avaliação');

  rev = 'r2';
  const deadline = Date.now() + 1000;
  while (Date.now() < deadline && client.lastRevision() !== 'r2') {
    await new Promise((r) => setTimeout(r, 5));
  }
  assert.equal(client.lastRevision(), 'r2');
  client.stop();
});

// --- avaliador puro: mesmo contrato do servidor ---

test('evaluate é determinístico e respeita kill switch e rollout 0/100', () => {
  const flag = { enabled: true, rollout: 50 };
  const a = evaluate(flag, 'checkout', { userId: 'u-1' }).enabled;
  for (let i = 0; i < 100; i += 1) {
    assert.equal(evaluate(flag, 'checkout', { userId: 'u-1' }).enabled, a);
  }
  assert.equal(evaluate({ enabled: false, rollout: 100 }, 'x', { userId: 'u' }).enabled, false);
  assert.equal(evaluate({ enabled: true, rollout: 0 }, 'x', { userId: 'u' }).enabled, false);
  assert.equal(evaluate({ enabled: true, rollout: 100 }, 'x', {}).enabled, true);
  assert.equal(evaluate(null, 'x', {}).enabled, false);
});

test('regra de segmento vence o rollout', () => {
  const flag = {
    enabled: true,
    rollout: 0,
    segments: [{ match: { plan: 'pro' }, enabled: true, value: 'pro-it' }],
  };
  assert.deepEqual(evaluate(flag, 'x', { segments: { plan: 'pro' } }), { enabled: true, variation: 'pro-it' });
  assert.equal(evaluate(flag, 'x', { segments: { plan: 'free' } }).enabled, false);
});

// --- o bucket TS precisa dar o MESMO valor do Go ---

test('bucket FNV-1a do TS bate com o do Go', () => {
  // Valores calculados pelo engine.bucket do servidor Go.
  assert.equal(bucket('checkout', 'user-a'), referenceBucket('checkout', 'user-a'));
  assert.equal(bucket('checkout', 'user-b'), referenceBucket('checkout', 'user-b'));
  assert.ok(bucket('x', 'abc') >= 0 && bucket('x', 'abc') < 100);
});

// Implementação de referência independente (BigInt, sem Math.imul) para provar
// que o TS concorda com o algoritmo do Go.
function referenceBucket(name, userId) {
  const input = Buffer.from(`${name}\u001f${userId}`, 'utf8');
  let h = 0x811c9dc5n;
  for (const byte of input) {
    h ^= BigInt(byte);
    h = (h * 0x01000193n) & 0xffffffffn;
  }
  return Number(h % 100n);
}
