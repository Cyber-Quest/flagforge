package httpapi

import (
	"io"
	"net/http"
	"strings"

	"github.com/Cyber-Quest/flagforge/docs"
)

// swaggerHTML é a página pública de documentação interativa.
//
// O Swagger UI VEM de CDN (não embutimos JS no binário distroless) e aponta para
// /openapi.yaml, que é servido pelo próprio processo — então "Try it out" sempre
// usa o contrato da versão que está no ar.
const swaggerHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>flagforge — API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    body { margin: 0; background: #fafafa; }
    .topbar { display: none; }
    .header { padding: 20px 32px; border-bottom: 1px solid #e5e5e5; background: #fff; }
    .header h1 { margin: 0 0 4px; font: 600 20px system-ui, sans-serif; }
    .header p { margin: 0; color: #555; font: 14px system-ui, sans-serif; }
    .header code { background: #f3f3f3; padding: 2px 6px; border-radius: 4px; }
  </style>
</head>
<body>
  <div class="header">
    <h1>flagforge — API</h1>
    <p>Contrato OpenAPI 3.1 da versão no ar. Use <code>Authorize</code> com a sua API key
    (<code>Bearer &lt;chave&gt;</code>) para testar as chamadas aqui mesmo.
    Spec cru: <a href="/openapi.yaml">/openapi.yaml</a> · Health: <a href="/healthz">/healthz</a></p>
  </div>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
  <script>
    window.ui = SwaggerUIBundle({
      url: '/openapi.yaml',
      dom_id: '#swagger-ui',
      presets: [SwaggerUIBundle.presets.apis],
      tryItOutEnabled: true,
      persistAuthorization: true,
      defaultModelsExpandDepth: -1,
      displayRequestDuration: true
    });
  </script>
</body>
</html>`

// serveDocs entrega o Swagger UI público.
func (s *Server) serveDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, swaggerHTML)
}

// serveOpenAPI entrega o spec embutido.
func (s *Server) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(docs.OpenAPI)
}

// isDocsPath reconhece a página de documentação (com ou sem barra final).
func isDocsPath(path string) bool {
	p := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/")
	return p == "/docs"
}

// isOpenAPIPath reconhece o spec cru.
func isOpenAPIPath(path string) bool {
	return strings.SplitN(path, "?", 2)[0] == "/openapi.yaml"
}
