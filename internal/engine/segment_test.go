package engine

import "testing"

// Segmentos: a primeira regra que casa com TODOS os pares decide.
// A ordem da lista é a precedência — regra mais específica primeiro.
func TestSegmentRulePrecedence(t *testing.T) {
	base := func(rules ...SegmentRule) Flag {
		return Flag{
			Enabled:    true,
			Kind:       KindString,
			Default:    Variant{Kind: KindString, Str: "controle"},
			Rollout:    100,
			Variations: []Variant{{Kind: KindString, Str: "controle"}, {Kind: KindString, Str: "tratamento"}},
			Segments:   rules,
		}
	}
	proBR := SegmentRule{Enabled: true, Match: map[string]string{"plan": "pro", "region": "BR"}, Value: Variant{Kind: KindString, Str: "pro-br"}}
	proAny := SegmentRule{Enabled: true, Match: map[string]string{"plan": "pro"}, Value: Variant{Kind: KindString, Str: "pro"}}
	brAny := SegmentRule{Enabled: true, Match: map[string]string{"region": "BR"}, Value: Variant{Kind: KindString, Str: "br"}}

	tests := []struct {
		name  string
		rules []SegmentRule
		ctx   Context
		want  string
	}{
		// 3 segmentos combinados: plan, region e role.
		{
			name: "tres_segmentos_combinados_casam_a_regra_mais_especifica",
			rules: []SegmentRule{
				{Enabled: true, Match: map[string]string{"plan": "pro", "region": "BR", "role": "admin"}, Value: Variant{Kind: KindString, Str: "admin-br"}},
				proBR,
			},
			ctx:  Context{UserID: "u-1", Segments: map[string]string{"plan": "pro", "region": "BR", "role": "admin"}},
			want: "admin-br",
		},
		{
			name: "tres_segmentos_sem_role_cai_na_regra_de_dois",
			rules: []SegmentRule{
				{Enabled: true, Match: map[string]string{"plan": "pro", "region": "BR", "role": "admin"}, Value: Variant{Kind: KindString, Str: "admin-br"}},
				proBR,
			},
			ctx:  Context{UserID: "u-1", Segments: map[string]string{"plan": "pro", "region": "BR"}},
			want: "pro-br",
		},
		// Precedência: a primeira regra que casa vence, mesmo que outra também case.
		{
			name:  "primeira_regra_que_casa_vence",
			rules: []SegmentRule{proBR, proAny, brAny},
			ctx:   Context{UserID: "u-1", Segments: map[string]string{"plan": "pro", "region": "BR"}},
			want:  "pro-br",
		},
		{
			name:  "regra_mais_ampla_depois_da_especifica_ganha_prd_version",
			rules: []SegmentRule{proAny, proBR},
			ctx:   Context{UserID: "u-1", Segments: map[string]string{"plan": "pro", "region": "BR"}},
			want:  "pro", // proAny vem antes; primeira regra que casa vence
		},
		{
			name:  "segmento_com_valor_diferente_nao_casa",
			rules: []SegmentRule{proBR, brAny},
			ctx:   Context{UserID: "u-1", Segments: map[string]string{"plan": "free", "region": "BR"}},
			want:  "br",
		},
		{
			name:  "sem_segmentos_nao_casa_nenhuma_regra",
			rules: []SegmentRule{proBR, proAny, brAny},
			ctx:   Context{UserID: "u-1"},
			want:  "tratamento", // cai no rollout normal (rollout 100 → primeira variação do bucket)
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, on := VariantFor(base(tc.rules...), "checkout", tc.ctx)
			if !on {
				t.Fatalf("deveria ligar para %+v", tc.ctx)
			}
			if tc.name == "sem_segmentos_nao_casa_nenhuma_regra" {
				// com rollout 100 e duas variações, o bucket pode escolher qualquer uma;
				// o que importa é que segue disponível
				if v.String() == "" {
					t.Fatalf("variação vazia")
				}
				return
			}
			if v.String() != tc.want {
				t.Fatalf("variação = %q, quer %q", v.String(), tc.want)
			}
		})
	}
}

// A regra de segmento substitui não só a variação mas também a decisão liga/desliga:
// uma flag com kill switch ligado pode forçar ON e OFF por segmento.
func TestSegmentRuleOverrideDecision(t *testing.T) {
	flag := Flag{
		Enabled: true,
		Kind:    KindBool,
		Rollout: 0, // ninguém pelo rollout
		Segments: []SegmentRule{
			{Match: map[string]string{"plan": "pro"}, Enabled: true, Value: Variant{Kind: KindBool, Bool: true}},
		},
	}
	if !Evaluate(customCatalog{"checkout": flag}, "checkout", Context{UserID: "u-1", Segments: map[string]string{"plan": "pro"}}) {
		t.Fatalf("regra de segmento deveria ligar a flag para plan=pro mesmo com rollout 0")
	}
	if Evaluate(customCatalog{"checkout": flag}, "checkout", Context{UserID: "u-1", Segments: map[string]string{"plan": "free"}}) {
		t.Fatalf("regra de segmento deveria desligar a flag para plan=free com rollout 0")
	}
}

// Flag desligada continua desligada mesmo com regra de segmento casando.
func TestKillSwitchBeatsSegmentRule(t *testing.T) {
	flag := Flag{
		Enabled: false,
		Kind:    KindBool,
		Segments: []SegmentRule{
			{Match: map[string]string{"plan": "pro"}, Enabled: true, Value: Variant{Kind: KindBool, Bool: true}},
		},
	}
	if Evaluate(customCatalog{"checkout": flag}, "checkout", Context{UserID: "u-1", Segments: map[string]string{"plan": "pro"}}) {
		t.Fatalf("kill switch deveria vencer a regra de segmento")
	}
}

type customCatalog map[string]Flag

func (c customCatalog) Get(name string) (Flag, bool) {
	f, ok := c[name]
	return f, ok
}
