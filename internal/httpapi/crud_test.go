package httpapi

import (
	"encoding/json"
	"testing"
)

// Base mínima em memória para os testes de contrato do FLAG-7.
type memRepo map[string]Record

func (m memRepo) Get(project, key string) (Record, bool) {
	r, ok := m[project+"/"+key]
	return r, ok
}

func (m memRepo) List(project string) []Record {
	var out []Record
	for k, r := range m {
		if len(k) > len(project) && k[:len(project)+1] == project+"/" {
			out = append(out, r)
		}
	}
	return out
}

func (m memRepo) Put(project string, r Record) error {
	m[project+"/"+r.Key] = r
	return nil
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	return NewServer(memRepo{})
}

func doJSON(t *testing.T, s *Server, method, path, body string) (int, string) {
	t.Helper()
	return s.Handle(method, path, body)
}

func TestCreateFlagValidation(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		status int
		field  string
	}{
		{"key_vazia", `{"key":"","kind":"bool"}`, 422, "key"},
		{"key_com_espaco", `{"key":"checkout novo","kind":"bool"}`, 422, "key"},
		{"kind_invalido", `{"key":"checkout","kind":"cor"}`, 422, "kind"},
		{"rollout_negativo", `{"key":"checkout","kind":"bool","rollout":-1}`, 422, "rollout"},
		{"rollout_maior_que_100", `{"key":"checkout","kind":"bool","rollout":101}`, 422, "rollout"},
		{"json_malformado", `{"key":`, 400, ""},
		{"body_vazio", ``, 400, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestServer(t)
			status, body := doJSON(t, s, "POST", "/v1/projects/p1/flags", tc.body)
			if status != tc.status {
				t.Fatalf("status = %d, quer %d (body=%s)", status, tc.status, body)
			}
			if tc.field != "" {
				var resp map[string]any
				if err := json.Unmarshal([]byte(body), &resp); err != nil {
					t.Fatalf("resposta não é JSON: %s", body)
				}
				errs, _ := resp["errors"].(map[string]any)
				if _, ok := errs[tc.field]; !ok {
					t.Fatalf("erro de validação deveria citar o campo %q; body=%s", tc.field, body)
				}
			}
		})
	}
}

func TestCreateFlagOK(t *testing.T) {
	s := newTestServer(t)
	status, body := doJSON(t, s, "POST", "/v1/projects/p1/flags", `{"key":"checkout","kind":"string","rollout":50}`)
	if status != 201 {
		t.Fatalf("status = %d, quer 201 (body=%s)", status, body)
	}
	if got := s.repo.List("p1"); len(got) != 1 || got[0].Key != "checkout" || got[0].Version != 1 {
		t.Fatalf("flag não criada corretamente: %+v", got)
	}
}

// Conflito de versão: PATCH carrega a versão vista; se a base mudou, 409.
func TestPatchConflict(t *testing.T) {
	s := newTestServer(t)
	if status, _ := doJSON(t, s, "POST", "/v1/projects/p1/flags", `{"key":"checkout","kind":"bool","rollout":10}`); status != 201 {
		t.Fatalf("create falhou: %d", status)
	}
	// primeira alteração: versão 1 -> 2
	if status, body := doJSON(t, s, "PATCH", "/v1/projects/p1/flags/checkout", `{"ifVersion":1,"rollout":20}`); status != 200 {
		t.Fatalf("patch ok falhou: %d %s", status, body)
	}
	// segunda com base velha: 409
	status, body := doJSON(t, s, "PATCH", "/v1/projects/p1/flags/checkout", `{"ifVersion":1,"rollout":30}`)
	if status != 409 {
		t.Fatalf("status = %d, quer 409 (body=%s)", status, body)
	}
	// versão atual obrigatória
	status, _ = doJSON(t, s, "PATCH", "/v1/projects/p1/flags/checkout", `{"rollout":30}`)
	if status != 422 {
		t.Fatalf("patch sem ifVersion = %d, quer 422", status)
	}
}

func TestPatchNotFound(t *testing.T) {
	s := newTestServer(t)
	status, _ := doJSON(t, s, "PATCH", "/v1/projects/p1/flags/nada", `{"ifVersion":1,"rollout":20}`)
	if status != 404 {
		t.Fatalf("status = %d, quer 404", status)
	}
}

// ?variation= devolve o tipo JSON nativo da variação.
func TestVariationEndpoint(t *testing.T) {
	s := newTestServer(t)
	doJSON(t, s, "POST", "/v1/projects/p1/flags", `{"key":"preco","kind":"number","enabled":true,"rollout":100,"default":0,"variations":[10.5,20]}`)

	status, body := s.Handle("GET", "/v1/projects/p1/flags/preco/variation?user=u-1", "")
	if status != 200 {
		t.Fatalf("status = %d, quer 200 (body=%s)", status, body)
	}
	var resp struct {
		Key       string `json:"key"`
		Enabled   bool   `json:"enabled"`
		Variation any    `json:"variation"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("resposta inválida: %s", body)
	}
	if !resp.Enabled {
		t.Fatalf("rollout 100 deveria ligar: %s", body)
	}
	if _, ok := resp.Variation.(float64); !ok {
		t.Fatalf("variação deveria ser número nativo, veio %T (%s)", resp.Variation, body)
	}

	// flag inexistente no endpoint de variação: default desligado, não 500
	status, body = s.Handle("GET", "/v1/projects/p1/flags/inexistente/variation?user=u-1", "")
	if status != 200 {
		t.Fatalf("flag inexistente = %d, quer 200 (body=%s)", status, body)
	}
}

// GET precisa devolver 404 quando não existe, 200 quando existe.
func TestGetFlag(t *testing.T) {
	s := newTestServer(t)
	doJSON(t, s, "POST", "/v1/projects/p1/flags", `{"key":"checkout","kind":"bool"}`)
	if status, _ := s.Handle("GET", "/v1/projects/p1/flags/checkout", ""); status != 200 {
		t.Fatalf("get existente = %d, quer 200", status)
	}
	if status, _ := s.Handle("GET", "/v1/projects/p1/flags/nada", ""); status != 404 {
		t.Fatalf("get inexistente = %d, quer 404", status)
	}
}
