package engine

// SegmentRule aplica um valor/estado a quem casa TODOS os pares de Match.
//
// Precedência: a primeira regra que casa vence. Regra mais específica
// (mais pares, ou simplesmente declarada antes) ganha — a ordem é o contrato,
// então o CRUD precisa preservar a ordem da lista.
type SegmentRule struct {
	// Match é o conjunto de segmentos exigidos. Um mapa vazio casa todos.
	Match map[string]string
	// Enabled força a decisão liga/desliga da flag para quem casa.
	Enabled bool
	// Value é a variação entregue quando Enabled é true.
	Value Variant
}

// matches diz se o contexto tem todos os pares de Match com o mesmo valor.
func (r SegmentRule) matches(ctx Context) bool {
	for k, want := range r.Match {
		if got, ok := ctx.Segments[k]; !ok || got != want {
			return false
		}
	}
	return true
}

// firstMatching devolve a primeira regra que casa com o contexto (ordem = precedência).
func firstMatching(rules []SegmentRule, ctx Context) (SegmentRule, bool) {
	if len(ctx.Segments) == 0 {
		return SegmentRule{}, false
	}
	for _, r := range rules {
		if r.matches(ctx) {
			return r, true
		}
	}
	return SegmentRule{}, false
}
