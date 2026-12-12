package engine

import "testing"

type mapCatalog map[string]Flag

func (m mapCatalog) Get(name string) (Flag, bool) {
	f, ok := m[name]
	return f, ok
}

// BenchmarkEvaluate mede o caminho quente: uma avaliação com flag resolvida.
//
// DoD do FLAG-5: 0 alocações. O teste TestEvaluateZeroAlloc é o portão —
// o benchmark é a medição.
func BenchmarkEvaluate(b *testing.B) {
	cat := mapCatalog{
		"checkout": {Enabled: true, Rollout: 50},
	}
	ctx := Context{UserID: "user-1234"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Evaluate(cat, "checkout", ctx) {
			_ = i
		}
	}
}

// BenchmarkEvaluateWithSegments mede o caminho quente quando a flag tem regras
// por segmento (FLAG-4) — o novo ponto de comparação por mapas.
func BenchmarkEvaluateWithSegments(b *testing.B) {
	cat := mapCatalog{
		"checkout": {
			Enabled: true,
			Rollout: 50,
			Segments: []SegmentRule{
				{Match: map[string]string{"plan": "pro", "region": "BR"}, Enabled: true},
				{Match: map[string]string{"plan": "pro"}, Enabled: true},
			},
		},
	}
	ctx := Context{UserID: "user-1234", Segments: map[string]string{"plan": "free", "region": "BR"}}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Evaluate(cat, "checkout", ctx) {
			_ = i
		}
	}
}

// TestEvaluateZeroAlloc é o teste que impede regressão de alocação no caminho quente.
func TestEvaluateZeroAlloc(t *testing.T) {
	cat := mapCatalog{
		"checkout": {Enabled: true, Rollout: 50},
	}

	ctx := Context{UserID: "user-1234"}
	if got := testing.AllocsPerRun(100, func() { Evaluate(cat, "checkout", ctx) }); got != 0 {
		t.Fatalf("Evaluate sem segmentos alocou %v vezes, quer 0", got)
	}

	seg := Context{UserID: "user-1234", Segments: map[string]string{"plan": "free"}}
	if got := testing.AllocsPerRun(100, func() { Evaluate(cat, "checkout", seg) }); got != 0 {
		t.Fatalf("Evaluate com contexto de segmentos alocou %v vezes, quer 0", got)
	}
}
