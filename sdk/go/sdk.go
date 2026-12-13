// Package sdk é o cliente Go do flagforge.
//
// Contrato com o servidor (o mesmo dos SDKs de outras linguagens):
//   - GET /v1/revision descobre se o snapshot mudou;
//   - GET /v1/projects/{p}/flags/{key}/variation avalia com o contexto;
//   - quando o servidor está fora, a última avaliação conhecida é servida do
//     snapshot local, sem erro (degradação explícita, nunca silenciosa).
package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/Cyber-Quest/flagforge/internal/engine"
)

// Context é o contexto de avaliação do cliente: quem é o usuário e a que
// segmentos ele pertence.
//
// É um tipo público do SDK de propósito: a API não pode expor tipos de
// internal/engine, que o Go proíbe importar de fora deste módulo. A tradução
// para o avaliador do servidor é interna.
type Context struct {
	// UserID identifica o usuário na avaliação (bucket do rollout).
	UserID string
	// Segments são os pares que casam regras de segmento (ex.: plan=pro).
	Segments map[string]string
}

// Config do cliente.
type Config struct {
	// BaseURL do servidor, ex. http://localhost:8080
	BaseURL string
	// Project usado nas rotas.
	Project string
	// APIKey enviada como Bearer.
	APIKey string
	// PollInterval de /v1/revision. Zero desliga o polling.
	PollInterval time.Duration
	// HTTPClient opcional.
	HTTPClient *http.Client
}

// Client é seguro para uso concorrente.
type Client struct {
	cfg  Config
	http *http.Client

	mu        sync.RWMutex
	revision  string
	snapshot  map[string]engine.Variant // key -> última variação conhecida
	enabled   map[string]bool
	lastError error

	stop chan struct{}
	once sync.Once
}

// New cria o cliente.
func New(cfg Config) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 3 * time.Second}
	}
	return &Client{
		cfg:      cfg,
		http:     hc,
		snapshot: map[string]engine.Variant{},
		enabled:  map[string]bool{},
	}
}

// LastRevision devolve a revision vista por último.
func (c *Client) LastRevision() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.revision
}

// LastError devolve o último erro de rede (nil quando o servidor está ok).
func (c *Client) LastError() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastError
}

// Start liga o polling de revision em background.
func (c *Client) Start(ctx context.Context) {
	if c.cfg.PollInterval <= 0 {
		return
	}
	c.stop = make(chan struct{})
	go func() {
		t := time.NewTicker(c.cfg.PollInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.stop:
				return
			case <-t.C:
				_ = c.refreshRevision(ctx)
			}
		}
	}()
}

// Stop encerra o polling.
func (c *Client) Stop() {
	c.once.Do(func() {
		if c.stop != nil {
			close(c.stop)
		}
	})
}

// refreshRevision consulta /v1/revision e, se mudou, marca o snapshot como velho.
func (c *Client) refreshRevision(ctx context.Context) error {
	body, err := c.get(ctx, "/v1/revision")
	if err != nil {
		c.setError(err)
		return err
	}
	var resp struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		c.setError(err)
		return err
	}
	c.mu.Lock()
	changed := resp.Revision != c.revision
	c.revision = resp.Revision
	if changed {
		// snapshot velho: as entradas são revalidadas na próxima avaliação
		c.snapshot = map[string]engine.Variant{}
		c.enabled = map[string]bool{}
	}
	c.mu.Unlock()
	return nil
}

// evaluate consulta a variação; em erro de rede devolve o snapshot local.
func (c *Client) evaluate(ctx context.Context, key string, flagCtx Context) (engine.Variant, bool, error) {
	path := fmt.Sprintf("/v1/projects/%s/flags/%s/variation?%s",
		url.PathEscape(c.cfg.Project), url.PathEscape(key), encodeContext(flagCtx))

	body, err := c.get(ctx, path)
	if err != nil {
		c.setError(err)
		// Fallback: último snapshot conhecido
		c.mu.RLock()
		v, ok := c.snapshot[key]
		on := c.enabled[key]
		c.mu.RUnlock()
		if !ok {
			return engine.Variant{}, false, fmt.Errorf("servidor indisponível e sem snapshot para %q: %w", key, err)
		}
		return v, on, nil
	}

	var resp struct {
		Key       string          `json:"key"`
		Enabled   bool            `json:"enabled"`
		Variation json.RawMessage `json:"variation"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		c.setError(err)
		return engine.Variant{}, false, err
	}
	var v engine.Variant
	if err := json.Unmarshal(resp.Variation, &v); err != nil {
		return engine.Variant{}, false, err
	}
	c.mu.Lock()
	c.snapshot[key] = v
	c.enabled[key] = resp.Enabled
	c.lastError = nil
	c.mu.Unlock()
	return v, resp.Enabled, nil
}

// Bool avalia uma flag booleana.
func (c *Client) Bool(ctx context.Context, key string, flagCtx Context) (bool, error) {
	v, on, err := c.evaluate(ctx, key, flagCtx)
	if err != nil {
		return false, err
	}
	return on && v.Kind == engine.KindBool && v.Bool, nil
}

// String avalia uma flag de texto.
func (c *Client) String(ctx context.Context, key string, flagCtx Context) (string, error) {
	v, _, err := c.evaluate(ctx, key, flagCtx)
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// Number avalia uma flag numérica.
func (c *Client) Number(ctx context.Context, key string, flagCtx Context) (float64, error) {
	v, _, err := c.evaluate(ctx, key, flagCtx)
	if err != nil {
		return 0, err
	}
	if v.Kind != engine.KindNumber {
		return 0, errors.New("flag não é numérica")
	}
	return v.Num, nil
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("servidor respondeu %d", res.StatusCode)
	}
	return body, nil
}

func (c *Client) setError(err error) {
	c.mu.Lock()
	c.lastError = err
	c.mu.Unlock()
}

// encodeContext serializa o contexto como a API espera (user + segment).
// toEngineContext traduz o contexto público para o avaliador do servidor.
// Fica privado de propósito: é detalhe de implementação, não contrato.
func toEngineContext(ctx Context) engine.Context {
	return engine.Context{UserID: ctx.UserID, Segments: ctx.Segments}
}

func encodeContext(ctx Context) string {
	q := url.Values{}
	if ctx.UserID != "" {
		q.Set("user", ctx.UserID)
	}
	if len(ctx.Segments) > 0 {
		var seg string
		for k, v := range ctx.Segments {
			if seg != "" {
				seg += ","
			}
			seg += k + ":" + v
		}
		q.Set("segment", seg)
	}
	return q.Encode()
}
