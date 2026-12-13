# Atualização — OpenTelemetry com propagação W3C

- **Card:** FLAG-20 — E4.2 — OpenTelemetry com propagação W3C
- **Data:** 2026-12-13
- **Branch:** `feat/flag-20-opentelemetry`
- **PR:** https://github.com/Cyber-Quest/flagforge/pull/20
- **Merge:** 9eb5f3b (squash em 2026-12-13)
- **Autor:** Wesley Campana

## Contexto

O card pede "spans em evaluate e escrita" com o DoD "trace completo de uma
avaliação visível no coletor". Antes disso, uma requisição lenta era um número no
histograma de latência: dava para saber **quanto**, nunca **onde**.

## Decisão

OTel SDK com exportador **OTLP/HTTP** e propagador **W3C TraceContext**
(`traceparent`). Desligado por padrão: só liga quando `FLAGFORGE_OTEL_ENDPOINT`
existe, então um deploy sem coletor não paga por span.

Três decisões que importam:

1. **O span de avaliação fica no handler, não em `engine.Evaluate`.**
   O motor é puro e continua **0 allocs/op** (benchmark rodado depois da mudança:
   34,05 ns/op, 0 B/op). Span no domínio trocaria essa garantia por conveniência.
   O span chama-se `flagforge.evaluate` e carrega `flagforge.project`,
   `flagforge.flag`, `flagforge.enabled` e `flagforge.variation` — o que se
   precisa para investigar uma avaliação.
2. **`ParentBased` sampler.** Quem decide se a trace é amostrada é a raiz (o
   cliente); o serviço respeita a decisão. `TraceIDRatioBased(1)` é o default e
   `FLAGFORGE_OTEL_SAMPLE` ajusta quando o volume cresce.
3. **`otelhttp` cria o span servidor e extrai o `traceparent`** — é o pai dos
   spans `flagforge.evaluate` / `flagforge.write`. Sem ele, cada serviço
   inventaria uma trace e a correlação com o cliente sumiria.

Alternativas descartadas:

- **instrumentar `engine`**: ver acima (0 allocs).
- **Zipkin/B3**: o card pede W3C; converter na borda é problema do coletor.
- **exporter de stdout**: simples de demonstrar, mas não é "visível no coletor"
  e não prova propagação.
- **sampling sempre 1**: em carga real o custo de export cresce linear; o ratio
  configurável evita reescrever depois.

## Diagrama

```mermaid
sequenceDiagram
  participant C as cliente (curl/SDK)
  participant H as Handler (otelhttp)
  participant Core as handleCore
  participant J as Jaeger (OTLP/HTTP)
  C->>H: GET /variation<br/>traceparent: 00-4bf9…-00f0…-01
  H->>H: extrai contexto W3C (span pai)
  H->>Core: ctx com span servidor "flagforge.http"
  Core->>Core: span "flagforge.evaluate"<br/>attrs: project, flag, enabled, variation
  Core-->>H: resposta
  H->>J: exporta spans (batcher OTLP 4318)
  Note over J: trace 4bf9… com servidor + avaliação
```

## Mudanças

- `internal/telemetry/telemetry.go` (novo): `Setup` lê `FLAGFORGE_OTEL_ENDPOINT`
  e `FLAGFORGE_OTEL_SAMPLE`, cria provider com resource `service.name=flagforge`,
  registra o propagador W3C e devolve `shutdown`.
- `internal/httpapi/tracing.go` (novo): `WithTracerProvider`,
  `tracedVariation`, `tracedWrite`.
- `internal/httpapi/server.go`: `tp`/`tracer` no `Server`; `Handler` envolve o
  pipeline com `otelhttp` (só quando há provider); `handleCore`/`handleAs`
  recebem `context.Context`; variação e escrita viram spans.
- `cmd/server/main.go`: liga o tracing e fecha o provider no shutdown.
- `compose.yaml`: `jaeger` (all-in-one, OTLP 4318, UI 16686) no profile `obs`;
  `FLAGFORGE_OTEL_ENDPOINT` na API (vazio = desligado).
- `internal/httpapi/tracing_test.go` (novo): 3 testes.
- `docs/observability.md`: seção de tracing.

## Trade-offs

- **Propagação só de entrada.** O serviço não tem chamada HTTP de saída hoje
  (o banco não é HTTP). Quando o SDK fizer chamadas a partir de outro serviço,
  ele precisa injetar `traceparent` — o exemplo está no doc.
- **Custo por span mesmo com propagador**: atributos de avaliação incluem a
  variação, o que é ótimo para depurar e caro em volume alto; daí o sampler.
- **Jaeger local**: em produção o destino natural é Tempo/Honeycomb/Datadog —
  trocar é só mudar o endpoint (OTLP é padrão).
- **Span de escrita não tem o valor antes/depois**: ganharia muito com
  `flagforge.old.version`/`new.version`; deixei para quando houver caso de uso.

## Evidências

Stack local com Jaeger, duas requisições com `traceparent` do cliente
(`00-4bf92f3577b34da6a3ce929d0e0e4736-…-01`). Consulta à API do Jaeger:

```
traceID: 4bf92f3577b34da6a3ce929d0e0e4736
  flagforge.http      530 µs
  flagforge.http     3356 µs
  flagforge.evaluate 3262 µs  flagforge.enabled=True flagforge.flag=pricing-limit
                              flagforge.project=seed flagforge.variation=100
  flagforge.write     441 µs  flagforge.operation=patch flagforge.project=seed
```

O `trace_id` do span exportado é **exatamente** o do header do cliente: a
propagação W3C funciona de ponta a ponta.

Benchmark do motor depois da mudança (garantia de que o span não entrou no
caminho quente):

```
BenchmarkEvaluate-4              34.05 ns/op   0 B/op   0 allocs/op
BenchmarkEvaluateWithSegments-4  135.4 ns/op   0 B/op   0 allocs/op
```

## Próximos passos

- FLAG-22 (k6) pode rodar com `--summary-export` e correlacionar p95 do painel
  com traces amostradas.
- Propagar `traceparent` do SDK para o serviço quando existir chamada
  cliente→serviço→serviço.
