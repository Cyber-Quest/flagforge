/**
 * Paridade entre SDKs: avalia os mesmos casos do teste Go e imprime JSON.
 * Chamado pelo sdk/go/parity_test.go — se os dois SDKs divergirem, o CI quebra.
 */
import { evaluate } from '../src/index.js';

function fakeFetch(response) {
  return async () => ({ ok: true, status: 200, json: async () => response });
}

const { FlagForge } = await import('../src/index.js');

async function clientValue(response, method, name, ctx) {
  const client = new FlagForge({
    baseURL: 'http://ff',
    project: 'p1',
    apiKey: 'k',
    fetch: fakeFetch(response),
  });
  return client[method](name, ctx);
}

const out = {
  bool_true: await clientValue({ key: 'b', enabled: true, variation: true }, 'bool', 'b', { userId: 'u' }),
  bool_false: await clientValue({ key: 'b', enabled: true, variation: false }, 'bool', 'b', { userId: 'u' }),
  string_azul: await clientValue({ key: 's', enabled: true, variation: 'azul' }, 'string', 's', {}),
  number_42_5: await clientValue({ key: 'n', enabled: true, variation: 42.5 }, 'number', 'n', {}),
  missing: await clientValue({ key: 'm', enabled: false, variation: false }, 'bool', 'm', { userId: 'u' }),
  kill_switch: evaluate({ enabled: false, rollout: 100 }, 'x', { userId: 'u' }).enabled,
  rollout_zero: evaluate({ enabled: true, rollout: 0 }, 'x', { userId: 'u' }).enabled,
  user_empty: evaluate({ enabled: true, rollout: 100 }, 'x', {}).enabled,
};

process.stdout.write(JSON.stringify(out));
