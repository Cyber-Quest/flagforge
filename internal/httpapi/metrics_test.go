package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/cache"
)

// O contrato do FLAG-19: /metrics expõe Prometheus (text/plain version=0.0.4)
// sem exigir API key, com contadores por rota e status.
func TestMetricsExposesPrometheusText(t *testing.T) {
	repo := NewMemRepo()
	repo.Put("p1", Record{Project: "p1", Key: "a", Enabled: true, Rollout: 100, Kind: "bool"})
	s := NewServer(repo).WithCache(cache.New(cacheSource{repo: repo}, time.Minute, nil))
	// CounterVec sem nenhuma observação não emite série (nem HELP). Tráfego
	// antes do scrape é o estado normal do Prometheus.
	s.Handle("GET", "/healthz", "")
	s.Handle("GET", "/v1/projects/p1/flags/a/variation", "")

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))

	if rec.Code != 200 {
		t.Fatalf("/metrics = %d, quer 200 (rota pública de scrape)", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Content-Type = %q, quer text/plain (formato de exposição Prometheus)", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"# HELP flagforge_http_requests_total",
		"# TYPE flagforge_http_requests_total counter",
		"flagforge_http_request_duration_seconds",
		"flagforge_cache_requests_total",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics não expõe %q", want)
		}
	}
}

// Rótulo de rota tem que ser normalizado: usar o path cru criaria uma série por
// flag e por projeto (cardinalidade explosiva no Prometheus).
func TestMetricsRouteLabelsDoNotLeakPaths(t *testing.T) {
	s := NewServer(NewMemRepo())
	for i := 0; i < 3; i++ {
		s.Handle("GET", "/v1/projects/projeto-secreto/flags/flag-secreta/variation?user=u", "")
	}
	s.Handle("GET", "/rota-que-nao-existe", "")

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()

	if strings.Contains(body, "projeto-secreto") || strings.Contains(body, "flag-secreta") {
		t.Fatalf("label de rota vazou o path:\n%s", body)
	}
	for _, want := range []string{
		`route="variation"`,
		`status="200"`,
		`route="other"`,
		`status="404"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics não tem %q:\n%s", want, body)
		}
	}
}

// Latência e erro por rota: um 401 precisa aparecer como status 401 na rota.
func TestMetricsCountsErrorsByRoute(t *testing.T) {
	kr, err := auth.ParseKeyring("admin:*:sk_metrics_0123456789")
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	s := NewServer(NewMemRepo()).WithAuth(kr)
	s.Handle("GET", "/v1/projects/p1/flags", "Bearer errada")

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `route="flags"`) || !strings.Contains(body, `status="401"`) {
		t.Fatalf("erro por rota não registrado:\n%s", body)
	}
}

// Cache hit/miss é o número que o dashboard usa para saber se o cache funciona.
func TestMetricsCountsCacheHits(t *testing.T) {
	repo := NewMemRepo()
	repo.Put("p1", Record{Project: "p1", Key: "a", Enabled: true, Rollout: 100, Kind: "bool"})
	now := time.Now()
	clk := func() time.Time { return now }
	s := NewServer(repo).WithCache(cache.New(cacheSource{repo: repo}, time.Minute, clk))

	s.Handle("GET", "/v1/projects/p1/flags/a/variation", "") // miss
	s.Handle("GET", "/v1/projects/p1/flags/a/variation", "") // hit

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`flagforge_cache_requests_total{result="hit"} 1`,
		`flagforge_cache_requests_total{result="miss"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("/metrics não tem %q:\n%s", want, body)
		}
	}
}

// A tabela de normalização é o contrato do label: mudar um path vira série nova.
func TestRouteLabel(t *testing.T) {
	cases := map[string]string{
		"/healthz":                          "healthz",
		"/v1/schema":                        "schema",
		"/v1/revision":                      "revision",
		"/v1/audit":                         "audit",
		"/v1/projects/p1/flags":             "flags",
		"/v1/projects/p1/flags/x":           "flag",
		"/v1/projects/p1/flags/x/variation": "variation",
		"/v1/projects/p1/flags/x/variation?user=alice": "variation",
		"/nada":    "other",
		"/metrics": "metrics",
	}
	for path, want := range cases {
		if got := routeLabel(path); got != want {
			t.Fatalf("routeLabel(%q) = %q, quer %q", path, got, want)
		}
	}
}

var _ = http.MethodGet
