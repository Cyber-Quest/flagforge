// Package httpapi expõe o serviço de flags por HTTP.
//
// O contrato do FLAG-7 é: escrita validada com mensagem útil e conflito de
// versão explícito (409). O FLAG-8 protege a superfície: toda rota, exceto
// health e schema público, exige API key comparada em tempo constante.
package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/cache"
	"github.com/Cyber-Quest/flagforge/internal/engine"
	"github.com/Cyber-Quest/flagforge/internal/ratelimit"
)

// Record é a flag persistida, com a versão otimista.
type Record struct {
	Project    string               `json:"project"`
	Key        string               `json:"key"`
	Enabled    bool                 `json:"enabled"`
	Rollout    int                  `json:"rollout"`
	Kind       string               `json:"kind"`
	Default    engine.Variant       `json:"default"`
	Variations []engine.Variant     `json:"variations,omitempty"`
	Segments   []engine.SegmentRule `json:"segments,omitempty"`
	Version    int                  `json:"version"`
	UpdatedBy  string               `json:"updatedBy,omitempty"`
}

// Repo é o contrato de persistência. A implementação em memória vive aqui;
// a de Postgres entra no FLAG-13 mantendo esta interface.
type Repo interface {
	Get(project, key string) (Record, bool)
	List(project string) []Record
	Put(project string, r Record) error
}

// Server resolve as rotas sobre um Repo e, quando configurado, exige API key.
type Server struct {
	repo    Repo
	auth    *auth.Keyring
	audit   Auditor
	limit   *ratelimit.Bucket
	cache   *cache.Cache
	metrics *metricsSet
	tp      *sdktrace.TracerProvider
	tracer  trace.Tracer
	mu      sync.Mutex
}

func NewServer(repo Repo) *Server {
	return &Server{repo: repo, metrics: newMetrics()}
}

// WithAuth liga a autenticação. Sem ele o servidor fica aberto — usado apenas
// pelos testes de contrato que não exercitam auth.
func (s *Server) WithAuth(kr *auth.Keyring) *Server {
	s.auth = kr
	return s
}

// WithAudit liga a trilha de auditoria append-only (FLAG-9).
func (s *Server) WithAudit(a Auditor) *Server {
	s.audit = a
	return s
}

// WithRateLimit liga o token bucket por API key (FLAG-10).
func (s *Server) WithRateLimit(b *ratelimit.Bucket) *Server {
	s.limit = b
	return s
}

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)

// publicPath diz quais rotas dispensam chave.
func publicPath(path string) bool {
	p := strings.TrimSuffix(path, "/")
	return p == "/healthz" || p == "/v1/schema"
}

// scopeFor mapeia método/rota no escopo exigido.
func scopeFor(method, path string) string {
	if method == "GET" {
		return "read"
	}
	return "write"
}

// HandleAuth é a porta única do servidor autenticado: (método, path, Authorization, body).
func (s *Server) HandleAuth(method, path, authorization, body string) (int, string) {
	status, resp, _ := s.handleFull(method, path, authorization, body)
	return status, resp
}

// handleFull devolve também os headers de limite (FLAG-10) e é o único lugar
// que observa métricas: toda requisição, inclusive as recusadas (401/403/429),
// passa por aqui.
func (s *Server) handleFull(method, path, authorization, body string) (int, string, map[string]string) {
	return s.handleObserved(context.Background(), method, path, authorization, body)
}

// handleObserved mede métricas e chamadas sem contexto (testes/CLI).
func (s *Server) handleObserved(ctx context.Context, method, path, authorization, body string) (int, string, map[string]string) {
	start := time.Now()
	status, resp, headers := s.handleCore(ctx, method, path, authorization, body)
	route := routeLabel(path)
	if route != "metrics" {
		s.metrics.observeRequest(method, route, status, time.Since(start))
	}
	return status, resp, headers
}

// handleCore é o pipeline em si (auth, limite de taxa, roteamento).
func (s *Server) handleCore(ctx context.Context, method, path, authorization, body string) (int, string, map[string]string) {
	headers := map[string]string{}
	actor := "anonymous"
	if s.auth != nil && !publicPath(path) {
		key, err := s.auth.Authenticate(authorization)
		if err != nil {
			return 401, errorJSON(err.Error()), headers
		}
		if scope := scopeFor(method, path); !key.Allows(scope) {
			return 403, errorJSON(fmt.Sprintf("escopo %q não autorizado para esta chave", scope)), headers
		}
		actor = key.Label
		if s.limit != nil {
			headers["X-RateLimit-Limit"] = strconv.Itoa(s.limit.Burst())
			headers["X-RateLimit-Policy"] = strconv.Itoa(s.limit.Rate()) + "/s"
			if !s.limit.Allow(key.Label) {
				retry := s.limit.RetryAfter(key.Label)
				headers["Retry-After"] = strconv.Itoa(int(retry/time.Second) + 1)
				headers["X-RateLimit-Remaining"] = "0"
				return 429, errorJSON("limite de requisições excedido para esta chave"), headers
			}
			remaining, _ := s.limit.Remaining(key.Label)
			headers["X-RateLimit-Remaining"] = strconv.Itoa(remaining)
		}
	}
	status, resp := s.handleAs(ctx, method, path, body, actor)
	return status, resp, headers
}

// Handler devolve o http.Handler do servidor real.
//
// /metrics é atendido antes do pipeline: é rota de scrape do Prometheus e não
// passa por autenticação (as métricas são agregadas; nenhum dado de flag vaza).
func (s *Server) Handler() http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Rotas de documentação e scrape são públicas e ficam fora do pipeline.
		switch {
		case isMetricsPath(r.URL.RequestURI()):
			s.metrics.handler.ServeHTTP(w, r)
			return
		case isDocsPath(r.URL.RequestURI()):
			s.serveDocs(w, r)
			return
		case isOpenAPIPath(r.URL.RequestURI()):
			s.serveOpenAPI(w, r)
			return
		}
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		status, resp, headers := s.handleObserved(r.Context(), r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), b.String())
		w.Header().Set("Content-Type", "application/json")
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, resp)
	})
	if s.tp == nil {
		return inner
	}
	// otelhttp cria o span servidor, extrai o `traceparent` W3C do header e
	// injeta o contexto na request — é o pai dos spans flagforge.evaluate/write.
	return otelhttp.NewHandler(inner, "flagforge.http")
}

// Handle é a porta única de entrada: o servidor HTTP real e os testes usam a mesma.
func (s *Server) Handle(method, path, body string) (int, string) {
	status, resp, _ := s.handleObserved(context.Background(), method, path, "", body)
	return status, resp
}

// handleAs é Handle com o ator que a auditoria vai registrar.
func (s *Server) handleAs(ctx context.Context, method, path, body, actor string) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Trilha de auditoria: somente leitura e somente append.
	if p := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/"); p == "/v1/audit" {
		if method != "GET" {
			return 405, errorJSON("a trilha de auditoria é somente leitura")
		}
		return s.auditList(path)
	}

	// Revision: o cliente compara para saber se o snapshot local é velho.
	if isRevisionPath(path) {
		if method != "GET" {
			return 405, errorJSON("revision é somente leitura")
		}
		return s.revisionJSON()
	}

	parts := splitPath(path)
	// /v1/projects/{project}/flags[/{key}[/variation]]
	if len(parts) < 4 || parts[0] != "v1" || parts[1] != "projects" || parts[3] != "flags" {
		if len(parts) == 1 && parts[0] == "healthz" {
			return 200, `{"status":"ok"}`
		}
		if len(parts) == 2 && parts[0] == "v1" && parts[1] == "schema" {
			return 200, SchemaJSON
		}
		return 404, errorJSON("rota inexistente")
	}
	project := parts[2]
	query := ""
	if i := strings.IndexByte(project, '?'); i >= 0 {
		project = project[:i]
	}
	if q := strings.SplitN(path, "?", 2); len(q) == 2 {
		query = q[1]
	}

	switch {
	case len(parts) == 4 && method == "POST":
		return s.tracedWrite(ctx, "create", project, func() (int, string) {
			return s.createAs(project, body, actor)
		})
	case len(parts) == 5 && method == "GET":
		return s.get(project, parts[4])
	case len(parts) == 5 && method == "PATCH":
		return s.tracedWrite(ctx, "patch", project, func() (int, string) {
			return s.patchAs(project, parts[4], body, actor)
		})
	case len(parts) == 6 && parts[5] == "variation" && method == "GET":
		return s.tracedVariation(ctx, project, parts[4], query)
	}
	return 405, errorJSON("método não permitido")
}

// SchemaJSON descreve o contrato público (o OpenAPI completo entra no FLAG-11).
const SchemaJSON = `{"version":"v1","auth":"Bearer <API key>","kinds":["bool","string","number"]}`

func splitPath(path string) []string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	var out []string
	for _, p := range strings.Split(strings.Trim(path, "/"), "/") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func errorJSON(msg string) string {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return string(b)
}

func validationJSON(errs map[string]string) string {
	b, _ := json.Marshal(map[string]any{"error": "validação falhou", "errors": errs})
	return string(b)
}

// createInput é o corpo aceito por POST /v1/projects/{p}/flags.
type createInput struct {
	Key        string            `json:"key"`
	Enabled    bool              `json:"enabled"`
	Rollout    int               `json:"rollout"`
	Kind       string            `json:"kind"`
	Default    json.RawMessage   `json:"default"`
	Variations []json.RawMessage `json:"variations"`
	Segments   []segmentInput    `json:"segments"`
}

type segmentInput struct {
	Match   map[string]string `json:"match"`
	Enabled bool              `json:"enabled"`
	Value   json.RawMessage   `json:"value"`
}

func (s *Server) create(project, body string) (int, string) {
	return s.createAs(project, body, "anonymous")
}

func (s *Server) createAs(project, body, actor string) (int, string) {
	if strings.TrimSpace(body) == "" {
		return 400, errorJSON("corpo vazio")
	}
	var in createInput
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		return 400, errorJSON("JSON malformado: " + err.Error())
	}
	errs := map[string]string{}
	if !keyPattern.MatchString(in.Key) {
		errs["key"] = "use 1-63 caracteres: minúsculas, dígitos, '.', '-' ou '_'; comece por letra ou dígito"
	}
	kind, ok := parseKind(in.Kind)
	if !ok {
		errs["kind"] = "kind deve ser um de: bool, string, number"
	}
	if in.Rollout < 0 || in.Rollout > 100 {
		errs["rollout"] = fmt.Sprintf("rollout deve estar entre 0 e 100 (recebido %d)", in.Rollout)
	}
	if len(errs) > 0 {
		return 422, validationJSON(errs)
	}
	if _, exists := s.repo.Get(project, in.Key); exists {
		return 409, errorJSON("flag já existe neste projeto: " + in.Key)
	}
	rec := Record{
		Project: project,
		Key:     in.Key,
		Enabled: in.Enabled,
		Rollout: in.Rollout,
		Kind:    in.Kind,
		Version: 1,
	}
	if in.Default != nil && string(in.Default) != "null" {
		v, err := decodeVariant(in.Default, kind)
		if err != nil {
			return 422, validationJSON(map[string]string{"default": err.Error()})
		}
		rec.Default = v
	}
	for i, raw := range in.Variations {
		v, err := decodeVariant(raw, kind)
		if err != nil {
			return 422, validationJSON(map[string]string{"variations": fmt.Sprintf("[%d] %s", i, err.Error())})
		}
		rec.Variations = append(rec.Variations, v)
	}
	for i, seg := range in.Segments {
		if len(seg.Match) == 0 {
			return 422, validationJSON(map[string]string{"segments": fmt.Sprintf("[%d] match vazio casa todos os contextos", i)})
		}
		sv := engine.Variant{}
		if len(seg.Value) > 0 && string(seg.Value) != "null" {
			v, err := decodeVariant(seg.Value, kind)
			if err != nil {
				return 422, validationJSON(map[string]string{"segments": fmt.Sprintf("[%d] %s", i, err.Error())})
			}
			sv = v
		}
		rec.Segments = append(rec.Segments, engine.SegmentRule{Match: seg.Match, Enabled: seg.Enabled, Value: sv})
	}
	if err := s.repo.Put(project, rec); err != nil {
		return 500, errorJSON(err.Error())
	}
	s.record(actor, "create", project, rec.Key, nil, snapshot(rec))
	s.invalidate(project)
	b, _ := json.Marshal(rec)
	return 201, string(b)
}

// patchInput exige ifVersion: quem edita declara a versão que viu.
type patchInput struct {
	IfVersion  *int              `json:"ifVersion"`
	Enabled    *bool             `json:"enabled"`
	Rollout    *int              `json:"rollout"`
	Default    json.RawMessage   `json:"default"`
	Variations []json.RawMessage `json:"variations"`
	Segments   []segmentInput    `json:"segments"`
	UpdatedBy  string            `json:"updatedBy"`
}

func (s *Server) patch(project, key, body string) (int, string) {
	return s.patchAs(project, key, body, "anonymous")
}

func (s *Server) patchAs(project, key, body, actor string) (int, string) {
	rec, ok := s.repo.Get(project, key)
	if !ok {
		return 404, errorJSON("flag não encontrada: " + key)
	}
	before := snapshot(rec)
	var in patchInput
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		return 400, errorJSON("JSON malformado: " + err.Error())
	}
	if in.IfVersion == nil {
		return 422, validationJSON(map[string]string{"ifVersion": "obrigatório: envie a versão que você leu"})
	}
	if *in.IfVersion != rec.Version {
		return 409, errorJSON(fmt.Sprintf("conflito de versão: você enviou %d, a versão atual é %d", *in.IfVersion, rec.Version))
	}
	if in.Rollout != nil {
		if *in.Rollout < 0 || *in.Rollout > 100 {
			return 422, validationJSON(map[string]string{"rollout": fmt.Sprintf("rollout deve estar entre 0 e 100 (recebido %d)", *in.Rollout)})
		}
		rec.Rollout = *in.Rollout
	}
	if in.Enabled != nil {
		rec.Enabled = *in.Enabled
	}
	kind, _ := parseKind(rec.Kind)
	if len(in.Default) > 0 && string(in.Default) != "null" {
		v, err := decodeVariant(in.Default, kind)
		if err != nil {
			return 422, validationJSON(map[string]string{"default": err.Error()})
		}
		rec.Default = v
	}
	if in.Variations != nil {
		rec.Variations = nil
		for i, raw := range in.Variations {
			v, err := decodeVariant(raw, kind)
			if err != nil {
				return 422, validationJSON(map[string]string{"variations": fmt.Sprintf("[%d] %s", i, err.Error())})
			}
			rec.Variations = append(rec.Variations, v)
		}
	}
	if in.Segments != nil {
		rec.Segments = nil
		for i, seg := range in.Segments {
			if len(seg.Match) == 0 {
				return 422, validationJSON(map[string]string{"segments": fmt.Sprintf("[%d] match vazio casa todos os contextos", i)})
			}
			sv := engine.Variant{}
			if len(seg.Value) > 0 && string(seg.Value) != "null" {
				v, err := decodeVariant(seg.Value, kind)
				if err != nil {
					return 422, validationJSON(map[string]string{"segments": fmt.Sprintf("[%d] %s", i, err.Error())})
				}
				sv = v
			}
			rec.Segments = append(rec.Segments, engine.SegmentRule{Match: seg.Match, Enabled: seg.Enabled, Value: sv})
		}
	}
	rec.Version++
	rec.UpdatedBy = in.UpdatedBy
	if err := s.repo.Put(project, rec); err != nil {
		return 500, errorJSON(err.Error())
	}
	s.record(actor, "update", project, rec.Key, before, snapshot(rec))
	s.invalidate(project)
	b, _ := json.Marshal(rec)
	return 200, string(b)
}

func (s *Server) get(project, key string) (int, string) {
	rec, ok := s.repo.Get(project, key)
	if !ok {
		return 404, errorJSON("flag não encontrada: " + key)
	}
	b, _ := json.Marshal(rec)
	return 200, string(b)
}

// variation responde ?variation= com o tipo JSON nativo (FLAG-3).
//
// Com cache ligado (FLAG-14), a avaliação não faz uma query por request: lê o
// snapshot em memória, que só recarrega no TTL ou após uma escrita (Invalidate).
func (s *Server) variation(project, key, query string) (int, string) {
	variant := engine.Variant{}
	enabled := false
	if s.cache != nil {
		if flag, ok := s.cache.Get(project, key); ok {
			variant, enabled = engine.VariantFor(flag, key, parseContext(query))
		}
	} else if rec, ok := s.repo.Get(project, key); ok {
		flag := toEngineFlag(rec)
		variant, enabled = engine.VariantFor(flag, key, parseContext(query))
	}
	resp := map[string]any{
		"key":       key,
		"enabled":   enabled,
		"variation": variant,
	}
	b, _ := json.Marshal(resp)
	return 200, string(b)
}

// invalidate derruba o snapshot do projeto após uma escrita aceita.
func (s *Server) invalidate(project string) {
	if s.cache != nil {
		s.cache.Invalidate(project)
	}
}

func parseContext(query string) engine.Context {
	ctx := engine.Context{Segments: map[string]string{}}

	// ParseQuery decodifica percent-encoding ("plan%3Apro" -> "plan:pro").
	// Não dá para fazer split manual: o SDK monta a URL com url.Values.Encode,
	// que codifica ":" como "%3A", e proxies de borda re-codificam reservados.
	// Sem decodificar, a regra de segmento seria descartada em silêncio.
	values, err := url.ParseQuery(query)
	if err != nil {
		return ctx
	}
	ctx.UserID = values.Get("user")
	// segment=plan:pro,region:BR — múltiplos pares e múltiplos parâmetros.
	for _, raw := range values["segment"] {
		for _, seg := range strings.Split(raw, ",") {
			if i := strings.IndexByte(seg, ':'); i > 0 {
				ctx.Segments[seg[:i]] = seg[i+1:]
			}
		}
	}
	return ctx
}

func toEngineFlag(r Record) engine.Flag {
	kind, _ := parseKind(r.Kind)
	return engine.Flag{
		Enabled:    r.Enabled,
		Rollout:    r.Rollout,
		Kind:       kind,
		Default:    r.Default,
		Variations: r.Variations,
		Segments:   r.Segments,
	}
}

func parseKind(s string) (engine.Kind, bool) {
	switch s {
	case "bool":
		return engine.KindBool, true
	case "string":
		return engine.KindString, true
	case "number":
		return engine.KindNumber, true
	}
	return engine.KindBool, false
}

// decodeVariant converte o JSON cru na variação do tipo declarado pela flag.
func decodeVariant(raw json.RawMessage, kind engine.Kind) (engine.Variant, error) {
	var v engine.Variant
	switch kind {
	case engine.KindString:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return v, fmt.Errorf("default/variação deve ser string para kind=string")
		}
		return engine.Variant{Kind: engine.KindString, Str: s}, nil
	case engine.KindNumber:
		var n float64
		if err := json.Unmarshal(raw, &n); err != nil {
			return v, fmt.Errorf("default/variação deve ser número para kind=number")
		}
		return engine.Variant{Kind: engine.KindNumber, Num: n}, nil
	default:
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return v, fmt.Errorf("default/variação deve ser booleano para kind=bool")
		}
		return engine.Variant{Kind: engine.KindBool, Bool: b}, nil
	}
}

// List devolve as flags de um projeto ordenadas por chave (usada pelo seed e pelo GET de coleção).
func (s *Server) List(project string) []Record {
	out := s.repo.List(project)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
