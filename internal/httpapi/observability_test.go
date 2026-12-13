package httpapi

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// O DoD do FLAG-19 tem duas metades: /metrics (coberto em metrics_test.go) e o
// dashboard mostrando tráfego real. Este teste é barato e pega o dashboard
// quebrado (JSON inválido, painel sem query, métrica renomeada) antes de subir.
func TestObservabilityDashboardConfig(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/observability/grafana/provisioning/dashboards/flagforge.json")
	if err != nil {
		t.Fatalf("dashboard ausente: %v", err)
	}
	var dash struct {
		UID    string `json:"uid"`
		Title  string `json:"title"`
		Panels []struct {
			Title   string `json:"title"`
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if err := json.Unmarshal(raw, &dash); err != nil {
		t.Fatalf("dashboard não é JSON válido: %v", err)
	}
	if dash.UID != "flagforge" || dash.Title == "" {
		t.Fatalf("dashboard sem uid/título: uid=%q title=%q", dash.UID, dash.Title)
	}
	if len(dash.Panels) < 4 {
		t.Fatalf("dashboard tem %d painéis, quer pelo menos 4", len(dash.Panels))
	}

	var exprs strings.Builder
	for _, p := range dash.Panels {
		if p.Title == "" || len(p.Targets) == 0 || p.Targets[0].Expr == "" {
			t.Fatalf("painel sem título ou sem query: %+v", p)
		}
		for _, tg := range p.Targets {
			exprs.WriteString(tg.Expr + "\n")
		}
	}
	all := exprs.String()
	for _, want := range []string{
		"flagforge_http_requests_total",
		"flagforge_http_request_duration_seconds_bucket",
		"flagforge_cache_requests_total",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("nenhum painel consulta %q", want)
		}
	}
}

// O scrape depende de dois arquivos; se um sumir, o dashboard fica vazio e o
// sintoma só aparece em produção.
func TestObservabilityStackWiring(t *testing.T) {
	prom, err := os.ReadFile("../../deploy/observability/prometheus.yml")
	if err != nil {
		t.Fatalf("prometheus.yml ausente: %v", err)
	}
	for _, want := range []string{"metrics_path: /metrics", "api:8080", "scrape_interval"} {
		if !strings.Contains(string(prom), want) {
			t.Fatalf("prometheus.yml não tem %q", want)
		}
	}

	ds, err := os.ReadFile("../../deploy/observability/grafana/provisioning/datasources/prometheus.yml")
	if err != nil {
		t.Fatalf("datasource do Grafana ausente: %v", err)
	}
	for _, want := range []string{"uid: prometheus", "http://prometheus:9090"} {
		if !strings.Contains(string(ds), want) {
			t.Fatalf("datasource não tem %q", want)
		}
	}

	compose, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatalf("compose.yaml ausente: %v", err)
	}
	for _, want := range []string{"prometheus:", "grafana:", `profiles: ["obs"]`, "3001:3000"} {
		if !strings.Contains(string(compose), want) {
			t.Fatalf("compose.yaml não tem %q", want)
		}
	}
}
