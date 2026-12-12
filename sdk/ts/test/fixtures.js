/**
 * Contrato de avaliação do flagforge para os testes do SDK.
 *
 * A fonte da verdade é o servidor Go (internal/engine). Estes são os MESMOS
 * casos da tabela de semântica de borda do FLAG-2 e do teste de variações do
 * FLAG-3, para provar que o SDK TS responde igual ao SDK Go.
 *
 * `expected` vem de uma execução real do SDK Go contra o mesmo fixture de
 * servidor (ver docs/updates/2026-12-12-sdk-ts.md).
 */
export const edgeCases = [
  // flag inexistente -> desligada
  { name: 'flag inexistente', request: '/v1/projects/p1/flags/nope/variation', response: { key: 'nope', enabled: false, variation: false }, expected: false },
  // kill switch vence rollout 100
  { name: 'flag desligada', request: '/v1/projects/p1/flags/off/variation', response: { key: 'off', enabled: false, variation: false }, expected: false },
  // usuário vazio com rollout 100 liga
  { name: 'usuario vazio + rollout 100', request: '/v1/projects/p1/flags/full/variation', response: { key: 'full', enabled: true, variation: true }, expected: true },
  // rollout 0 desliga
  { name: 'rollout 0', request: '/v1/projects/p1/flags/zero/variation', response: { key: 'zero', enabled: false, variation: false }, expected: false },
];

export const variantCases = [
  { name: 'boolean true', response: { key: 'b', enabled: true, variation: true }, expected: true },
  { name: 'boolean false', response: { key: 'b', enabled: true, variation: false }, expected: false },
  { name: 'string', response: { key: 's', enabled: true, variation: 'azul' }, expected: 'azul' },
  { name: 'numero', response: { key: 'n', enabled: true, variation: 42.5 }, expected: 42.5 },
  { name: 'string vazia', response: { key: 's', enabled: true, variation: '' }, expected: '' },
];
