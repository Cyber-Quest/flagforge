package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metricsSet é o conjunto de métricas do FLAG-19, com registry próprio.
//
// Registry próprio (e não o default do processo) é o que permite criar dois
// servidores no mesmo teste sem panic de "duplicate metrics collector
// registration" — e mantém o pacote sem estado global.
type metricsSet struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	cache    *prometheus.CounterVec
	handler  http.Handler
}

func newMetrics() *metricsSet {
	reg := prometheus.NewRegistry()

	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "flagforge",
		Subsystem: "http",
		Name:      "requests_total",
		Help:      "Requisições HTTP atendidas, por rota, método e status.",
	}, []string{"route", "method", "status"})

	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "flagforge",
		Subsystem: "http",
		Name:      "request_duration_seconds",
		Help:      "Latência de atendimento HTTP por rota.",
		Buckets:   prometheus.DefBuckets,
	}, []string{"route"})

	cacheGets := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "flagforge",
		Subsystem: "cache",
		Name:      "requests_total",
		Help:      "Consultas ao cache de flags: hit (snapshot local) ou miss (carregado da origem).",
	}, []string{"result"})

	reg.MustRegister(requests, duration, cacheGets)

	return &metricsSet{
		requests: requests,
		duration: duration,
		cache:    cacheGets,
		handler:  promhttp.HandlerFor(reg, promhttp.HandlerOpts{}),
	}
}

func (m *metricsSet) observeRequest(method, route string, status int, elapsed time.Duration) {
	m.requests.WithLabelValues(route, method, strconv.Itoa(status)).Inc()
	m.duration.WithLabelValues(route).Observe(elapsed.Seconds())
}

func (m *metricsSet) observeCache(hit bool) {
	result := "miss"
	if hit {
		result = "hit"
	}
	m.cache.WithLabelValues(result).Inc()
}

// isMetricsPath reconhece a rota de scrape (comparação sem barra final).
func isMetricsPath(path string) bool {
	return strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/") == "/metrics"
}

// routeLabel normaliza o path para um rótulo de cardinalidade fixa.
//
// Usar o path cru criaria uma série por projeto, por flag e por id de requisição
// — o clássico jeito de derrubar o Prometheus. O contrato é: toda rota tem um
// rótulo, e nada que venha do cliente entra nele.
func routeLabel(path string) string {
	p := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/")
	switch p {
	case "/healthz":
		return "healthz"
	case "/v1/schema":
		return "schema"
	case "/v1/revision":
		return "revision"
	case "/v1/audit":
		return "audit"
	case "/metrics":
		return "metrics"
	}
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	// /v1/projects/{project}/flags[/{key}[/variation]]
	if len(parts) >= 4 && parts[0] == "v1" && parts[1] == "projects" && parts[3] == "flags" {
		switch len(parts) {
		case 4:
			return "flags"
		case 5:
			return "flag"
		case 6:
			if parts[5] == "variation" {
				return "variation"
			}
		}
	}
	return "other"
}
