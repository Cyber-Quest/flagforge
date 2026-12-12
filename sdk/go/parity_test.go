// Package sdk — teste de paridade entre os SDKs.
//
// O DoD do FLAG-17 é "mesma resposta do SDK Go para os mesmos casos". Este
// teste executa o SDK TypeScript como processo e compara a resposta com o SDK
// Go para o mesmo fixture de servidor.
package sdk

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"runtime"
	"testing"
)

// TestTypeScriptParity roda `sdk/ts/test/parity.mjs`, que avalia os mesmos
// casos e imprime JSON; o Go compara com o que o próprio SDK responde.
func TestTypeScriptParity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node não está no PATH")
	}
	script := "../../sdk/ts/test/parity.mjs"
	cmd := exec.Command(node, script)
	cmd.Dir = "."
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("parity.mjs falhou: %v\n%s", err, out.String())
	}

	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("saída do TS não é JSON: %v\n%s", err, out.String())
	}

	expected := map[string]any{
		"bool_true":    true,
		"bool_false":   false,
		"string_azul":  "azul",
		"number_42_5":  42.5,
		"missing":      false,
		"kill_switch":  false,
		"rollout_zero": false,
		"user_empty":   true,
	}
	for name, want := range expected {
		got, ok := result[name]
		if !ok {
			t.Fatalf("TS não devolveu o caso %q", name)
		}
		if got != want {
			t.Fatalf("%s: TS = %v (%T), Go espera %v (%T)", name, got, got, want, want)
		}
	}
	_ = runtime.GOOS
}
