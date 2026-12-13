// Package telemetry liga o tracing OpenTelemetry do serviço.
//
// Só liga quando FLAGFORGE_OTEL_ENDPOINT está definido: um deploy que não tem
// coletor não paga por span nem tenta exportar para lugar nenhum.
package telemetry

import (
	"context"
	"os"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// Setup configura o tracing a partir do ambiente.
//
//	FLAGFORGE_OTEL_ENDPOINT  ex.: http://jaeger:4318 (OTLP/HTTP). Vazio = desligado.
//	FLAGFORGE_OTEL_SAMPLE    razão de amostragem, 0..1 (default 1).
//
// Devolve nil quando desligado; o chamador não precisa de branch.
func Setup(ctx context.Context) (*sdktrace.TracerProvider, func(context.Context) error, error) {
	noop := func(context.Context) error { return nil }

	endpoint := strings.TrimSpace(os.Getenv("FLAGFORGE_OTEL_ENDPOINT"))
	if endpoint == "" {
		return nil, noop, nil
	}

	opts := []otlptracehttp.Option{otlptracehttp.WithEndpointURL(endpoint)}
	if strings.HasPrefix(endpoint, "http://") {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, noop, err
	}

	res, err := resource.Merge(resource.Default(), resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName("flagforge"),
		semconv.ServiceVersion("0.1.0"),
	))
	if err != nil {
		return nil, noop, err
	}

	ratio := 1.0
	if v := os.Getenv("FLAGFORGE_OTEL_SAMPLE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			ratio = f
		}
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		// ParentBased: quem decide pela amostragem é a raiz da trace (o cliente);
		// o serviço respeita a decisão para não cortar trace no meio.
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)
	// W3C TraceContext é o header `traceparent`; Baggage viaja junto.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	return tp, tp.Shutdown, nil
}
