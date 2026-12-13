package httpapi

import (
	"reflect"
	"testing"
)

// A query chega percent-encoded na vida real: o SDK monta com
// url.Values.Encode (":" vira "%3A") e proxies de borda re-codificam caracteres
// reservados. O parser tem que decodificar antes de separar os pares — senão a
// regra de segmento é descartada em silêncio e o cliente recebe o default.
//
// Bug encontrado no deploy público (FLAG-21): no local o curl mandava
// "segment=plan:pro" cru, então passava; no Vercel chegava "plan%3Apro".
func TestParseContextDecodesPercentEncoding(t *testing.T) {
	cases := []struct {
		name  string
		query string
		user  string
		segs  map[string]string
	}{
		{"query crua", "user=alice&segment=plan:pro", "alice", map[string]string{"plan": "pro"}},
		{"dois-pontos encodado", "user=alice&segment=plan%3Apro", "alice", map[string]string{"plan": "pro"}},
		{"dois-pontos e virgula encodados", "segment=plan%3Apro%2Cregion%3ABR", "", map[string]string{"plan": "pro", "region": "BR"}},
		{"user com espaco encodado", "user=ana%20maria", "ana maria", map[string]string{}},
		{"segment repetido", "segment=plan:pro&segment=region:BR", "", map[string]string{"plan": "pro", "region": "BR"}},
		{"sem query", "", "", map[string]string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := parseContext(tc.query)
			if ctx.UserID != tc.user {
				t.Fatalf("UserID = %q, quer %q", ctx.UserID, tc.user)
			}
			if !reflect.DeepEqual(ctx.Segments, tc.segs) {
				t.Fatalf("Segments = %v, quer %v", ctx.Segments, tc.segs)
			}
		})
	}
}
