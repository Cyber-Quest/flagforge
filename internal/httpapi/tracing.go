package httpapi

import (
	"context"
	"encoding/json"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// WithTracerProvider liga o tracing (FLAG-20). Sem ele o servidor não cria span
// nenhum: o custo é zero em quem não configurou coletor.
func (s *Server) WithTracerProvider(tp *sdktrace.TracerProvider) *Server {
	s.tp = tp
	s.tracer = tp.Tracer("github.com/Cyber-Quest/flagforge/httpapi")
	return s
}

// tracedVariation embrulha a avaliação num span.
//
// O span fica AQUI e não em engine.Evaluate de propósito: o avaliador é puro e
// alocado zero vezes no caminho quente (FLAG-5). Instrumentar o motor trocaria
// "0 alocações" por "0 alocações fora do tracing" — e span não é responsabilidade
// do domínio.
func (s *Server) tracedVariation(ctx context.Context, project, key, query string) (int, string) {
	if s.tracer == nil {
		return s.variation(project, key, query)
	}
	_, span := s.tracer.Start(ctx, "flagforge.evaluate")
	defer span.End()

	status, resp := s.variation(project, key, query)
	span.SetAttributes(
		attribute.String("flagforge.project", project),
		attribute.String("flagforge.flag", key),
		attribute.Int("http.status_code", status),
	)
	var out struct {
		Enabled   bool `json:"enabled"`
		Variation any  `json:"variation"`
	}
	if json.Unmarshal([]byte(resp), &out) == nil {
		span.SetAttributes(
			attribute.Bool("flagforge.enabled", out.Enabled),
			attribute.String("flagforge.variation", toAttr(out.Variation)),
		)
	}
	return status, resp
}

// tracedWrite embrulha criação/edição num span, com a operação e o status.
func (s *Server) tracedWrite(ctx context.Context, op, project string, fn func() (int, string)) (int, string) {
	if s.tracer == nil {
		return fn()
	}
	_, span := s.tracer.Start(ctx, "flagforge.write")
	defer span.End()

	status, resp := fn()
	span.SetAttributes(
		attribute.String("flagforge.operation", op),
		attribute.String("flagforge.project", project),
		attribute.Int("http.status_code", status),
	)
	// O create devolve o registro; aproveita para etiquetar a flag no span.
	var rec struct {
		Key string `json:"key"`
	}
	if json.Unmarshal([]byte(resp), &rec) == nil && rec.Key != "" {
		span.SetAttributes(attribute.String("flagforge.flag", rec.Key))
	}
	return status, resp
}

// toAttr converte a variação (bool/string/número) para atributo de span.
func toAttr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		b, _ := json.Marshal(t)
		return string(b)
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

var _ trace.Span
