package auth

import (
	"crypto/sha256"
	"testing"
)

func TestConstantTimeKeyCompare(t *testing.T) {
	hash := sha256.Sum256([]byte("sk_live_abc"))
	// A comparação é por digest (32 bytes fixos), então o tempo não depende
	// do tamanho nem do prefixo comum da chave.
	cases := []struct {
		name string
		key  string
		want bool
	}{
		{"chave_correta", "sk_live_abc", true},
		{"chave_errada_mesmo_tamanho", "sk_live_abd", false},
		{"prefixo_correto_resto_errado", "sk_live_abc0000000", false},
		{"vazia", "", false},
		{"longa_demais", "sk_live_abc********************************************************", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ConstantTimeKeyEquals(hash[:], tc.key); got != tc.want {
				t.Fatalf("ConstantTimeKeyEquals = %v, quer %v", got, tc.want)
			}
		})
	}
}

// A comparação usa subtle: bytes iguais e bytes que diferem só no último
// posição contam como chaves diferentes.
func TestDigestDiffersLastByte(t *testing.T) {
	hash := sha256.Sum256([]byte("secret-value"))
	bad := append([]byte(nil), hash[:]...)
	bad[len(bad)-1] ^= 0xff
	if ConstantTimeDigestEquals(hash[:], bad) {
		t.Fatalf("digests diferentes não deveriam casar")
	}
	if !ConstantTimeDigestEquals(hash[:], hash[:]) {
		t.Fatalf("digest igual deveria casar")
	}
}
