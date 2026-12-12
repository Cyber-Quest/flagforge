// Package engine avalia flags para um contexto de usuário.
//
// O esqueleto existe para fixar a fronteira do domínio antes dos cards E1:
// o avaliador recebe uma flag e um contexto e devolve uma decisão determinística.
// As decisões de borda (usuário vazio, rollout 0/100, flag inexistente),
// as variações tipadas e as regras por segmento entram nos cards FLAG-2..FLAG-4.
package engine

// Context é o contexto de avaliação enviado pelo chamador.
type Context struct {
	UserID   string
	Segments map[string]string
}

// Decide devolve se a flag está ligada para o contexto.
//
// TODO(FLAG-1): contrato ainda não fechado — ver docs/updates/README.md.
func Decide(_ Context) bool {
	return false
}
