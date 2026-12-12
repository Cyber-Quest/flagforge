package engine

import "hash/fnv"

// Flag é uma feature flag registrada no catálogo.
type Flag struct {
	// Enabled desliga a flag inteira. Quando false, Evaluate devolve false
	// para todo contexto — inclusive com Rollout 100.
	Enabled bool
	// Rollout é o percentual de usuários em que a flag fica ligada, de 0 a 100.
	Rollout int
	// Kind é o tipo da variação entregue (boolean, string ou número).
	Kind Kind
	// Default é a variação entregue quando a flag não liga.
	Default Variant
	// Variations são as variações sorteadas por bucket quando a flag liga.
	// Vazio significa "só liga/desliga": o valor ligado é bool true.
	Variations []Variant
	// Segments são as regras por segmento, em ordem de precedência.
	// A primeira que casar com o contexto decide com Enabled/Value.
	Segments []SegmentRule
}

// Catalog resolve flags por nome. A implementação de produção fica no FLAG-13;
// aqui a interface existe para fixar a semântica de "flag inexistente".
type Catalog interface {
	// Get devolve a flag e true quando ela existe no catálogo.
	Get(name string) (Flag, bool)
}

// Evaluate decide se a flag `name` está ligada para o contexto.
//
// A semântica de borda está documentada em docs/updates/2026-12-12-semantica-de-borda.md.
// Cada regra abaixo é explícita e coberta por teste de tabela em evaluate_test.go:
//
//  1. flag inexistente (ou catálogo nil) -> false;
//  2. flag desligada -> false, mesmo com Rollout 100;
//  3. Rollout <= 0 -> false; Rollout >= 100 -> true;
//  4. usuário vazio com rollout parcial -> false (sem chave de bucket, não há
//     como separá-lo de forma individual; ligar todos seria decisão implícita);
//  5. usuário não vazio com rollout parcial -> bucket por hash FNV-1a do UserID.
//
// A partir do FLAG-4 (regras por segmento) o hash usa a chave do segmento que
// casa com o contexto, com UserID como fallback.
func Evaluate(c Catalog, name string, ctx Context) bool {
	if c == nil {
		return false
	}
	flag, ok := c.Get(name)
	if !ok {
		return false
	}
	return evaluated(flag, ctx)
}

// evaluated aplica as regras 2 a 5 sobre a flag já resolvida.
//
// Antes delas, uma regra de segmento que casa decide liga/desliga e valor
// (FLAG-4): o kill switch continua vencendo, porque evaluated verificou
// Enabled antes de chegar aqui.
func evaluated(flag Flag, ctx Context) bool {
	if !flag.Enabled {
		return false
	}
	if rule, ok := firstMatching(flag.Segments, ctx); ok {
		return rule.Enabled
	}
	switch {
	case flag.Rollout >= 100:
		return true
	case flag.Rollout <= 0:
		return false
	case ctx.UserID == "":
		return false
	}
	return bucket("", ctx.UserID) < flag.Rollout
}

// bucket devolve a posição do usuário no rollout, de 0 a 99.
//
// O hash inclui o nome da flag: trocar a flag muda a distribuição, o que é
// intencional (grupos diferentes não precisam coincidir entre flags).
func bucket(name, userID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	_, _ = h.Write([]byte{0x1f}) // separador: "ab"+"c" não colide com "a"+"bc"
	_, _ = h.Write([]byte(userID))
	return int(h.Sum32() % 100)
}
