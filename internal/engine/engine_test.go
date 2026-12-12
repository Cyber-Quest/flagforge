package engine

import "testing"

func TestDecideIsDeterministic(t *testing.T) {
	ctx := Context{UserID: "u-1", Segments: map[string]string{"plan": "pro"}}
	first := Decide(ctx)
	for i := 0; i < 100; i++ {
		if got := Decide(ctx); got != first {
			t.Fatalf("Decide não é determinístico: primeira=%v iteração %d=%v", first, i, got)
		}
	}
}
