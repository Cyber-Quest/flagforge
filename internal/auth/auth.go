package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Key é uma API key autorizada: digest SHA-256 e os escopos permitidos.
type Key struct {
	Digest [32]byte
	Scopes map[string]bool
	Label  string
}

// Keyring resolve requisição -> Key autorizada. As chaves vêm de FLAGFORGE_API_KEYS.
type Keyring struct {
	byDigest map[[32]byte]Key
}

// ParseKeyring lê a variável de ambiente no formato:
//
//	label:scope1,scope2:plaintext_key;label2:*:outra_chave
//
// O plaintext nunca fica na struct: só o digest SHA-256 é guardado em memória.
func ParseKeyring(spec string) (*Keyring, error) {
	kr := &Keyring{byDigest: map[[32]byte]Key{}}
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return kr, nil
	}
	for _, entry := range strings.Split(spec, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ":")
		if len(parts) != 3 {
			return nil, fmt.Errorf("entrada de API key inválida: use label:escopos:chave")
		}
		label, scopes, plain := parts[0], parts[1], parts[2]
		if label == "" || len(plain) < 16 {
			return nil, fmt.Errorf("entrada de API key inválida (%s): chave deve ter ao menos 16 caracteres", label)
		}
		scopeSet := map[string]bool{}
		for _, s := range strings.Split(scopes, ",") {
			if s = strings.TrimSpace(s); s != "" {
				scopeSet[s] = true
			}
		}
		key := Key{Digest: sha256.Sum256([]byte(plain)), Scopes: scopeSet, Label: label}
		kr.byDigest[key.Digest] = key
	}
	if len(kr.byDigest) == 0 {
		return nil, errors.New("nenhuma API key válida na variável FLAGFORGE_API_KEYS")
	}
	return kr, nil
}

// Authenticate devolve a Key da requisição, ou erro quando ausente/desconhecida.
//
// A comparação é em tempo constante: o digest do header é calculado e comparado
// com subtle.ConstantTimeCompare contra cada digest guardado — sem early return
// por prefixo, e sem erro que revele se a chave "quase" casou.
func (kr *Keyring) Authenticate(header string) (Key, error) {
	presented := presentedKey(header)
	if presented == "" {
		return Key{}, errors.New("API key ausente: envie Authorization: Bearer <chave>")
	}
	digest := sha256.Sum256([]byte(presented))
	var matched Key
	found := 0
	for d, k := range kr.byDigest {
		if subtle.ConstantTimeCompare(d[:], digest[:]) == 1 {
			matched = k
			found = 1
		}
	}
	if found == 0 {
		return Key{}, errors.New("API key inválida")
	}
	return matched, nil
}

// Allows diz se a chave tem o escopo pedido ("*" libera tudo).
func (k Key) Allows(scope string) bool {
	return k.Scopes["*"] || k.Scopes[scope]
}

func presentedKey(header string) string {
	header = strings.TrimSpace(header)
	lower := strings.ToLower(header)
	if strings.HasPrefix(lower, "bearer ") {
		return strings.TrimSpace(header[len("bearer "):])
	}
	if strings.HasPrefix(lower, "apikey ") {
		return strings.TrimSpace(header[len("apikey "):])
	}
	return ""
}

// ConstantTimeDigestEquals compara dois digests em tempo constante.
func ConstantTimeDigestEquals(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}

// ConstantTimeKeyEquals compara o digest guardado com a chave em claro recebida.
func ConstantTimeKeyEquals(digest []byte, presented string) bool {
	if presented == "" {
		return false
	}
	got := sha256.Sum256([]byte(presented))
	return subtle.ConstantTimeCompare(digest, got[:]) == 1
}

// Hash é exposto para o CLI de rotação de chaves (FLAG-23).
func Hash(plain string) string {
	d := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(d[:])
}

// Labels lista os rótulos das chaves carregadas (sem expor chave alguma).
func (kr *Keyring) Labels() []string {
	out := make([]string, 0, len(kr.byDigest))
	for _, k := range kr.byDigest {
		out = append(out, k.Label)
	}
	sort.Strings(out)
	return out
}
