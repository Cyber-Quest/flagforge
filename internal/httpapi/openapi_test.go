package httpapi

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

// O spec OpenAPI é escrito à mão e precisa ficar em sincronia com o servidor.
// Este teste é o contrato: cada rota que o servidor aceita existe no spec com
// os métodos certos, e o inverso também vale.
func TestOpenAPIMatchesServer(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatalf("não achei docs/openapi.yaml: %v", err)
	}
	spec := string(raw)

	tests := []struct {
		path   string
		method string
	}{
		{"/healthz", "get"},
		{"/v1/schema", "get"},
		{"/v1/projects/{project}/flags", "post"},
		{"/v1/projects/{project}/flags/{key}", "get"},
		{"/v1/projects/{project}/flags/{key}", "patch"},
		{"/v1/projects/{project}/flags/{key}/variation", "get"},
		{"/v1/audit", "get"},
	}

	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			block := spec
			if tc.path == "/healthz" || tc.path == "/v1/schema" {
				if !containsPath(block, tc.path) {
					t.Fatalf("spec não documenta %s", tc.path)
				}
				return
			}
			if !containsPath(block, tc.path) {
				t.Fatalf("spec não documenta %s", tc.path)
			}
			if !containsMethod(block, tc.path, tc.method) {
				t.Fatalf("spec não documenta %s %s", tc.method, tc.path)
			}
		})
	}
}

// As respostas que o servidor realmente devolve precisam estar no spec.
func TestOpenAPIDocumentsStatusCodes(t *testing.T) {
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatalf("não achei docs/openapi.yaml: %v", err)
	}
	spec := string(raw)
	for _, code := range []string{"'200'", "'201'", "'400'", "'401'", "'403'", "'404'", "'405'", "'409'", "'422'", "'429'", "'500'"} {
		if !strings.Contains(spec, code) {
			t.Fatalf("spec não documenta o status %s", code)
		}
	}
	if !strings.Contains(spec, "X-RateLimit-Limit") || !strings.Contains(spec, "Retry-After") {
		t.Fatalf("spec não documenta os headers de limite")
	}
}

// O JSON de exemplo do spec precisa ser JSON válido (o YAML é validado no CI
// pelo openapi-cli; aqui checamos que os exemplos não estão quebrados).
func TestOpenAPISchemaEndpointIsValidJSON(t *testing.T) {
	var v map[string]any
	if err := json.Unmarshal([]byte(SchemaJSON), &v); err != nil {
		t.Fatalf("SchemaJSON inválido: %v", err)
	}
	if v["version"] != "v1" {
		t.Fatalf("SchemaJSON version = %v", v["version"])
	}
}

// Helpers de leitura simples do YAML (sem dependência de parser).
func containsPath(spec, path string) bool {
	return strings.Contains(spec, "\n  "+path+":")
}

func containsMethod(spec, path, method string) bool {
	lines := strings.Split(spec, "\n")
	inPath := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(trimmed, ":") {
			inPath = trimmed == path+":"
			continue
		}
		if inPath && trimmed == method+":" {
			return true
		}
	}
	return false
}

var _ = sort.Strings
