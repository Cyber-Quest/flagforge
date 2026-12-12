package engine

import (
	"strings"
	"testing"
)

// memCatalog é o catálogo de teste: mapa nome -> flag.
type memCatalog map[string]Flag

func (m memCatalog) Get(name string) (Flag, bool) {
	f, ok := m[name]
	return f, ok
}

// nilCatalog devolve "não existe" para tudo, sem panic.
type nilCatalog struct{}

func (nilCatalog) Get(string) (Flag, bool) { return Flag{}, false }

// A tabela abaixo é a fonte da verdade da semântica de borda do FLAG-2.
// Cada linha documenta uma decisão explícita; o nome do teste é o nome da decisão.
func TestEvaluateEdgeSemantics(t *testing.T) {
	full := memCatalog{"checkout": {Enabled: true, Rollout: 100}}
	off := memCatalog{"checkout": {Enabled: false, Rollout: 100}}
	zero := memCatalog{"checkout": {Enabled: true, Rollout: 0}}
	half := memCatalog{"checkout": {Enabled: true, Rollout: 50}}

	users := make([]string, 20)
	for i := range users {
		users[i] = "user-" + string(rune('a'+i))
	}

	tests := []struct {
		name string
		cat  Catalog
		flag string
		ctx  Context
		want bool
	}{
		// --- flag inexistente ---
		{"flag_inexistente_e_desligada", memCatalog{}, "nope", Context{UserID: "u-1"}, false},
		{"flag_inexistente_catalogo_nil_e_desligada", nil, "nope", Context{UserID: "u-1"}, false},
		{"flag_inexistente_catalogo_vazio_struct_e_desligada", nilCatalog{}, "nope", Context{UserID: "u-1"}, false},
		{"nome_vazio_com_catalogo_nao_quebra", full, "", Context{UserID: "u-1"}, false},

		// --- usuário vazio ---
		{"usuario_vazio_com_rollout_100_liga", full, "checkout", Context{}, true},
		{"usuario_vazio_com_flag_desligada_desliga", off, "checkout", Context{}, false},
		{"usuario_vazio_com_rollout_0_desliga", zero, "checkout", Context{}, false},

		// --- rollout 0 / 100 ---
		{"rollout_100_liga_para_todos_os_usuarios", full, "checkout", Context{UserID: "u-1"}, true},
		{"rollout_0_desliga_para_todos_os_usuarios", zero, "checkout", Context{UserID: "u-1"}, false},
		{"flag_desligada_vence_rollout_100", off, "checkout", Context{UserID: "u-1"}, false},

		// --- determinismo do rollout ---
		{"rollout_50_e_deterministico", half, "checkout", Context{UserID: "u-1"}, Evaluate(half, "checkout", Context{UserID: "u-1"})},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Evaluate(tc.cat, tc.flag, tc.ctx); got != tc.want {
				t.Fatalf("Evaluate(%v, %q, %+v) = %v, quer %v", tc.cat, tc.flag, tc.ctx, got, tc.want)
			}
		})
	}

	// O rollout de 50% precisa distribuir, não sortear: mesma entrada, mesmo
	// resultado sempre, e universo de usuários com os dois lados.
	first := Evaluate(half, "checkout", Context{UserID: users[0]})
	for _, u := range users {
		if Evaluate(half, "checkout", Context{UserID: u}) != Evaluate(half, "checkout", Context{UserID: u}) {
			t.Fatalf("rollout 50%% não é determinístico para %q", u)
		}
	}
	var on int
	for _, u := range users {
		if Evaluate(half, "checkout", Context{UserID: u}) {
			on++
		}
	}
	if on == 0 || on == len(users) {
		t.Fatalf("rollout 50%% deveria separar os usuários; todos os 20 deram o mesmo lado (on=%d)", on)
	}
	_ = first
}

// Flag desligada nunca liga, qualquer que seja o contexto.
func TestDisabledFlagNeverTurnsOn(t *testing.T) {
	cat := memCatalog{"x": {Enabled: false, Rollout: 100}}
	for _, ctx := range []Context{{}, {UserID: ""}, {UserID: "u-1", Segments: map[string]string{"plan": "pro"}}} {
		if Evaluate(cat, "x", ctx) {
			t.Fatalf("flag desligada ligou para %+v", ctx)
		}
	}
}

// O mesmo contexto produz o mesmo resultado: o contrato do épico FLAG-1.
func TestEvaluateIsDeterministic(t *testing.T) {
	cat := memCatalog{"checkout": {Enabled: true, Rollout: 50}}
	ctxs := []Context{{UserID: "u-1"}, {UserID: "u-2"}, {UserID: ""}, {UserID: "u-3", Segments: map[string]string{"region": strings.ToLower("BR")}}}
	for _, ctx := range ctxs {
		first := Evaluate(cat, "checkout", ctx)
		for i := 0; i < 50; i++ {
			if got := Evaluate(cat, "checkout", ctx); got != first {
				t.Fatalf("Evaluate não é determinístico para %+v: primeira=%v iteração %d=%v", ctx, first, i, got)
			}
		}
	}
}
