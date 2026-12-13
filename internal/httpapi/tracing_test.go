package httpapi

import (
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// setupTracer cria um provider com exportador em memória e o propagador W3C,
// que é o que o coletor real (Jaeger/Tempo) espera.
func setupTracer(t *testing.T) (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return tp, exp
}

func spanNamed(t *testing.T, exp *tracetest.InMemoryExporter, name string) tracetest.SpanStub {
	t.Helper()
	var found *tracetest.SpanStub
	for _, s := range exp.GetSpans() {
		stub := s
		if stub.Name == name {
			found = &stub
		}
	}
	if found == nil {
		var got []string
		for _, s := range exp.GetSpans() {
			got = append(got, s.Name)
		}
		t.Fatalf("span %q não exportado; spans: %v", name, got)
	}
	return *found
}

func attrOf(span tracetest.SpanStub, key string) string {
	for _, a := range span.Attributes {
		if string(a.Key) == key {
			return a.Value.Emit()
		}
	}
	return ""
}

// DoD do FLAG-20: uma avaliação produz trace completo no coletor, com o
// trace_id vindo do header W3C `traceparent` do cliente.
func TestEvaluationSpanIsExportedWithTraceparent(t *testing.T) {
	tp, exp := setupTracer(t)
	repo := NewMemRepo()
	repo.Put("p1", Record{Project: "p1", Key: "checkout", Enabled: true, Rollout: 100, Kind: "bool"})

	s := NewServer(repo).WithTracerProvider(tp)

	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequest("GET", "/v1/projects/p1/flags/checkout/variation?user=alice", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, quer 200", rec.Code)
	}

	span := spanNamed(t, exp, "flagforge.evaluate")
	if got := span.SpanContext.TraceID().String(); got != traceID {
		t.Fatalf("trace_id = %s, quer %s (propagação W3C quebrada)", got, traceID)
	}
	if attrOf(span, "flagforge.project") != "p1" || attrOf(span, "flagforge.flag") != "checkout" {
		t.Fatalf("atributos do span incompletos: %v", span.Attributes)
	}
	if attrOf(span, "flagforge.enabled") != "true" {
		t.Fatalf("span não registra o resultado da avaliação: %v", span.Attributes)
	}
}

// O card fala em spans "em evaluate e escrita": criação/edição também aparece,
// senão uma escrita lenta não tem onde ser investigada.
func TestWriteSpanIsExported(t *testing.T) {
	tp, exp := setupTracer(t)
	s := NewServer(NewMemRepo()).WithTracerProvider(tp)

	status, _ := s.Handle("POST", "/v1/projects/p1/flags", `{"key":"nova","kind":"bool","enabled":true,"rollout":100}`)
	if status != 201 {
		t.Fatalf("status = %d, quer 201", status)
	}

	span := spanNamed(t, exp, "flagforge.write")
	if attrOf(span, "flagforge.operation") != "create" {
		t.Fatalf("operação do span = %q, quer create", attrOf(span, "flagforge.operation"))
	}
	if attrOf(span, "http.status_code") != "201" {
		t.Fatalf("status do span = %q, quer 201", attrOf(span, "http.status_code"))
	}
}

// Sem provider configurado o servidor continua funcionando: tracing é opcional
// e um deploy que não define endpoint não pode pagar por span.
func TestTracingIsOptional(t *testing.T) {
	s := NewServer(NewMemRepo())
	status, _ := s.Handle("GET", "/healthz", "")
	if status != 200 {
		t.Fatalf("status = %d sem tracer", status)
	}
}
