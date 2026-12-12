package engine

import "hash/fnv"

// Flag é uma feature flag registrada no catálogo.
type Flag struct {
	// Enabled desliga a flag inteira. Quando false, Evaluate devolve false
	// para todo contexto — inclusive com Rollout 100.
	Enabled bool
	// Rollout é o percentual de usuários em que a flag fica ligada, de 0 a 100.
	Rollout int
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
func Evaluate(c Catalog, name string, ctx Context) bool {
	if c == nil {
		return false
	}
	flag, ok := c.Get(name)
	if !ok {
		return false
	}
	if !flag.Enabled {
		return false
	}
	switch {
	case flag.Rollout >= 100:
		return true
	case flag.Rollout <= 0:
		return false
	case ctx.UserID == "":
		return false
	}
	return bucket(name, ctx.UserID) < flag.Rollout
}

// bucket devolve a posição do usuário no rollout, de 0 a 99.
//
// O hash inclui o nome da flag: trocar a flag muda a distribuição, o que é
// intencional (grupos diferentes não precisam coincidir entre flags).
func bucket(name, userID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	_, _ = h.Write([]byte{0x1f}) // separador para não colidir "ab"+"c" com "a"+"bc"
	_, _ = h.Write([]byte(userID))
	return int(h.Sum32() % 100)
}
