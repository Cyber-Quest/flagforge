// Package engine avalia flags para um contexto de usuário.
//
// As decisões de borda da avaliação (flag inexistente, rollout 0/100, usuário
// vazio) estão em evaluate.go e são cobertas por teste de tabela em
// evaluate_test.go — ver docs/updates/2026-12-12-semantica-de-borda.md.
package engine

// Context é o contexto de avaliação enviado pelo chamador.
type Context struct {
	UserID   string
	Segments map[string]string
}

// Decide devolve se a flag está ligada para o contexto.
//
// Deprecated: semântica indefinida; use Evaluate com um Catalog.
func Decide(_ Context) bool {
	return false
}
