// Package docs expõe os artefatos de documentação versionados no repositório.
//
// O spec é embutido no binário para ser servido em /openapi.yaml e alimentar o
// Swagger UI em /docs: a documentação viaja junto com a versão da API, sem
// depender de hospedagem separada.
package docs

import _ "embed"

// OpenAPI é a especificação OpenAPI 3.1 da API.
//
//go:embed openapi.yaml
var OpenAPI []byte
