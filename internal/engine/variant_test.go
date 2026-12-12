package engine

import (
	"encoding/json"
	"testing"
)

// O endpoint ?variation= precisa devolver tipos JSON nativos:
// boolean sem aspas, string entre aspas, número sem aspas.
func TestVariantJSONShape(t *testing.T) {
	tests := []struct {
		name    string
		variant Variant
		want    string
	}{
		{"boolean_true", Variant{Kind: KindBool, Bool: true}, "true"},
		{"boolean_false", Variant{Kind: KindBool, Bool: false}, "false"},
		{"string", Variant{Kind: KindString, Str: "azul"}, `"azul"`},
		{"string_vazia", Variant{Kind: KindString, Str: ""}, `""`},
		{"numero", Variant{Kind: KindNumber, Num: 42.5}, "42.5"},
		{"numero_zero", Variant{Kind: KindNumber, Num: 0}, "0"},
		{"zero_value_eh_booleano_false", Variant{}, "false"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.variant)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("JSON = %s, quer %s", got, tc.want)
			}
		})
	}
}

func TestVariantString(t *testing.T) {
	tests := []struct {
		variant Variant
		want    string
	}{
		{Variant{Kind: KindBool, Bool: true}, "true"},
		{Variant{Kind: KindString, Str: "azul"}, "azul"},
		{Variant{Kind: KindNumber, Num: 42.5}, "42.5"},
	}
	for _, tc := range tests {
		if got := tc.variant.String(); got != tc.want {
			t.Fatalf("%+v.String() = %q, quer %q", tc.variant, got, tc.want)
		}
	}
}

// Sem escolha de variação (fora do rollout ou flag desligada), o
// avaliador de variação devolve o default e false.
func TestVariantForEdgeCases(t *testing.T) {
	flag := Flag{
		Enabled: true,
		Kind:    KindString,
		Default: Variant{Kind: KindString, Str: "controle"},
		Rollout: 0,
	}
	v, on := VariantFor(flag, "checkout", Context{UserID: "u-1"})
	if on {
		t.Fatalf("rollout 0 não deveria ligar")
	}
	if v.String() != "controle" {
		t.Fatalf("default = %q, quer controle", v.String())
	}
}

// Usuário escolhido pelo rollout recebe a variação da posição do bucket.
func TestVariantForSplitsPopulation(t *testing.T) {
	flag := Flag{
		Enabled: true,
		Kind:    KindString,
		Default: Variant{Kind: KindString, Str: "controle"},
		Rollout: 100,
		Variations: []Variant{
			{Kind: KindString, Str: "controle"},
			{Kind: KindString, Str: "tratamento"},
		},
	}
	seen := map[string]bool{}
	for _, u := range []string{"u-1", "u-2", "u-3", "u-4", "u-5", "u-6", "u-7", "u-8"} {
		v, on := VariantFor(flag, "checkout", Context{UserID: u})
		if !on {
			t.Fatalf("rollout 100 deveria ligar para %q", u)
		}
		seen[v.String()] = true
	}
	if !seen["controle"] || !seen["tratamento"] {
		t.Fatalf("as duas variações deveriam aparecer, seen=%v", seen)
	}
}
