package engine

import (
	"encoding/json"
	"strconv"
)

// Kind identifica o tipo JSON de uma variação.
type Kind int

const (
	// KindBool é a variação ligado/desligado — o zero value, para que
	// a flag que só tem liga/desliga continue funcionando sem mudança.
	KindBool Kind = iota
	KindString
	KindNumber
)

// Variant é o valor entregue por uma flag: boolean, string ou número.
//
// O campo relevante é escolhido por Kind; os demais ficam zerados.
// O zero value de Variant é uma variação booleana falsa.
type Variant struct {
	Kind Kind
	Bool bool
	Str  string
	Num  float64
}

// String é a representação textual, usada em logs e no SDK.
func (v Variant) String() string {
	switch v.Kind {
	case KindString:
		return v.Str
	case KindNumber:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	default:
		return strconv.FormatBool(v.Bool)
	}
}

// jsonVariant força o JSON nativo do tipo escolhido: booleano sem aspas,
// string entre aspas, número sem aspas.
type jsonVariant Variant

func (v Variant) MarshalJSON() ([]byte, error) {
	switch v.Kind {
	case KindString:
		return json.Marshal(v.Str)
	case KindNumber:
		return json.Marshal(v.Num)
	default:
		return json.Marshal(v.Bool)
	}
}

func (v *Variant) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*v = Variant{Kind: KindString, Str: s}
		return nil
	}
	if string(data) == "true" || string(data) == "false" {
		var b bool
		if err := json.Unmarshal(data, &b); err != nil {
			return err
		}
		*v = Variant{Kind: KindBool, Bool: b}
		return nil
	}
	var n float64
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*v = Variant{Kind: KindNumber, Num: n}
	return nil
}

// VariantFor escolhe a variação da flag para o contexto.
//
// A decisão liga/desliga é a mesma de Evaluate (kill switch, rollout 0/100,
// usuário vazio). Quando liga e a flag tem Variations não vazias, o bucket do
// usuário escolhe Variations[bucket % len(Variations)] — o mesmo hash do rollout,
// portanto determinístico no processo e entre processos.
// Quando não liga, devolve Default e false.
//
// Segmentos (FLAG-4): se uma regra casa, ela decide — a primeira em ordem de
// precedência. Regra que casa e está Enabled devolve Value. Regra que casa e
// está desligada devolve Default, false.
func VariantFor(flag Flag, name string, ctx Context) (Variant, bool) {
	if !flag.Enabled {
		return flag.Default, false
	}
	if rule, ok := firstMatching(flag.Segments, ctx); ok {
		if !rule.Enabled {
			return flag.Default, false
		}
		return rule.Value, true
	}
	if !evaluated(flag, ctx) {
		return flag.Default, false
	}
	if len(flag.Variations) == 0 {
		// Flag sem variações: liga com o default (ou true, se não houver default).
		if flag.Default.Kind == KindBool && !flag.Default.Bool {
			return Variant{Kind: KindBool, Bool: true}, true
		}
		return flag.Default, true
	}
	return flag.Variations[bucket(name, ctx.UserID)%len(flag.Variations)], true
}
