/**
 * SDK TypeScript do flagforge.
 *
 * Contrato idêntico ao SDK Go (sdk/go): mesmos métodos, mesma semântica de
 * fallback (servidor fora → último snapshot; sem snapshot → erro explícito) e
 * mesma propriedade de polling (só recarrega quando a revision muda).
 *
 * Sem dependências: `fetch` nativo do Node 20+ e `node:test` nos testes.
 */

/**
 * Hash FNV-1a de 32 bits, igual ao usado em internal/engine (Go).
 * Operações diferentes de + e * são feitas com Math.imul para manter 32 bits.
 */
function fnv1a32(str) {
  let h = 0x811c9dc5;
  for (let i = 0; i < str.length; i += 1) {
    h ^= str.charCodeAt(i) & 0xff;
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

/** Posição do usuário no rollout, 0..99 — espelha engine.bucket do servidor. */
export function bucket(name, userId) {
  return fnv1a32(`${name}\u001f${userId}`) % 100;
}

const Kind = Object.freeze({ Bool: 'bool', String: 'string', Number: 'number' });

/**
 * Avaliador puro, espelho de engine.Evaluate/VariantFor (sem rede).
 *
 * Regras (as mesmas do FLAG-2/3/4):
 *  1. flag inexistente → default, false
 *  2. enabled=false → default, false
 *  3. rollout >= 100 → liga; rollout <= 0 → desliga
 *  4. usuário vazio em rollout parcial → desliga
 *  5. senão, bucket(name, userId) < rollout decide
 */
export function evaluate(flag, name, ctx = {}) {
  const found = Boolean(flag);
  if (!found) return { enabled: false, variation: flag?.default ?? false };
  if (!flag.enabled) return { enabled: false, variation: flag.default ?? false };

  const rule = (flag.segments || []).find((s) =>
    Object.entries(s.match || {}).every(([k, v]) => (ctx.segments || {})[k] === v),
  );
  if (rule) {
    return rule.enabled
      ? { enabled: true, variation: rule.value ?? flag.default ?? true }
      : { enabled: false, variation: flag.default ?? false };
  }

  if (flag.rollout >= 100) return { enabled: true, variation: flag.default ?? true };
  if (flag.rollout <= 0) return { enabled: false, variation: flag.default ?? false };
  if (!ctx.userId) return { enabled: false, variation: flag.default ?? false };
  return bucket(name, ctx.userId) < flag.rollout
    ? { enabled: true, variation: flag.default ?? true }
    : { enabled: false, variation: flag.default ?? false };
}

/** Erro de rede/serviço com o contexto que o operador precisa. */
export class FlagForgeError extends Error {
  constructor(message, cause) {
    super(message);
    this.name = 'FlagForgeError';
    this.cause = cause;
  }
}

/**
 * Cliente com estado: cache do snapshot por flag e polling de revision.
 */
export class FlagForge {
  constructor(options) {
    this.options = {
      pollIntervalMs: 0,
      fetch: globalThis.fetch,
      ...options,
    };
    if (!this.options.baseURL) throw new FlagForgeError('baseURL é obrigatório');
    if (!this.options.project) throw new FlagForgeError('project é obrigatório');
    this.snapshot = new Map();
    this.revision = null;
    this.error = null;
    this.timer = null;
  }

  lastRevision() {
    return this.revision;
  }

  /** Último erro de rede (null quando o servidor está ok). */
  lastError() {
    return this.error;
  }

  /** Liga o polling de /v1/revision. Retorna o próprio cliente. */
  start() {
    if (!this.options.pollIntervalMs) return this;
    this.timer = setInterval(() => {
      this.#refreshRevision().catch(() => {});
    }, this.options.pollIntervalMs);
    if (typeof this.timer.unref === 'function') this.timer.unref();
    return this;
  }

  stop() {
    if (this.timer) clearInterval(this.timer);
    this.timer = null;
    return this;
  }

  async #refreshRevision() {
    const body = await this.#get('/v1/revision');
    const rev = body.revision;
    if (rev !== this.revision) {
      this.revision = rev;
      this.snapshot.clear();
    }
    return rev;
  }

  async #get(path) {
    const res = await this.options.fetch(`${this.options.baseURL}${path}`, {
      headers: { Authorization: `Bearer ${this.options.apiKey}` },
    });
    if (!res.ok) {
      throw new FlagForgeError(`servidor respondeu ${res.status}`);
    }
    return res.json();
  }

  /**
   * Avalia a flag. Em erro de rede devolve o último snapshot, se houver;
   * sem snapshot, rejeita com erro explícito.
   */
  async #evaluate(name, ctx) {
    const query = new URLSearchParams();
    if (ctx.userId) query.set('user', ctx.userId);
    if (ctx.segments && Object.keys(ctx.segments).length > 0) {
      query.set('segment', Object.entries(ctx.segments).map(([k, v]) => `${k}:${v}`).join(','));
    }
    const path = `/v1/projects/${encodeURIComponent(this.options.project)}/flags/${encodeURIComponent(name)}/variation?${query}`;

    try {
      const body = await this.#get(path);
      const result = { enabled: Boolean(body.enabled), variation: body.variation };
      this.snapshot.set(name, result);
      this.error = null;
      return result;
    } catch (err) {
      this.error = err;
      const cached = this.snapshot.get(name);
      if (cached) return cached;
      throw new FlagForgeError(`servidor indisponível e sem snapshot para "${name}"`, err);
    }
  }

  async bool(name, ctx) {
    const r = await this.#evaluate(name, ctx);
    return r.enabled && r.variation === true;
  }

  async string(name, ctx) {
    const r = await this.#evaluate(name, ctx);
    return String(r.variation ?? '');
  }

  async number(name, ctx) {
    const r = await this.#evaluate(name, ctx);
    const n = Number(r.variation);
    if (Number.isNaN(n)) throw new FlagForgeError(`flag "${name}" não é numérica`);
    return n;
  }

  /** Variação crua, com o tipo JSON nativo (boolean, string ou número). */
  async variation(name, ctx) {
    const r = await this.#evaluate(name, ctx);
    return r.variation;
  }
}

export { Kind };
