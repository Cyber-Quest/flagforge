// Package ratelimit implementa token bucket por chave.
//
// O relógio é injetado para que o teste da rajada e da recuperação não dependa
// de sleep: `New(rate, burst, now)` com `now` trocável.
//
// O estado guarda só `tokens` fracionário e `last`. O reenchimento é contínuo
// (elapsed * rate) e o resíduo fracionário fica em `tokens`; `last` avançar
// para `now` a cada visita é seguro porque nada é recalculado a partir dele
// além do que já foi creditado uma única vez.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Bucket é um token bucket com reenchimento contínuo.
type Bucket struct {
	mu    sync.Mutex
	rate  float64 // tokens por segundo
	burst float64 // capacidade máxima
	now   func() time.Time
	state map[string]*bucketState
}

type bucketState struct {
	tokens float64
	last   time.Time
}

// New cria um limitador de `rate` tokens por segundo com rajada de `burst`.
// `now` nulo usa time.Now.
func New(rate, burst int, now func() time.Time) *Bucket {
	if now == nil {
		now = time.Now
	}
	if rate < 1 {
		rate = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &Bucket{
		rate:  float64(rate),
		burst: float64(burst),
		now:   now,
		state: map[string]*bucketState{},
	}
}

// refill credita os tokens ganhos desde `last`. Deve ser chamado com mu.
//
// `last` avança SEMPRE, inclusive quando o bucket está cheio: o tempo passado
// com o bucket cheio já foi "perdido" (excedente descartado) e não pode ser
// recontado depois do consumo. O resíduo fracionário fica em `tokens` e não se
// perde entre chamadas. Fronteiras exatas (200ms em 10/s) produzem em float
// 1.9999999…; por isso o crédito é arredondado ao inteiro mais próximo quando
// está a menos de 1e-9 — sem somar epsilon, que acumularia.
func (b *Bucket) refill(s *bucketState, now time.Time) {
	if s.last.IsZero() {
		s.last = now
		s.tokens = b.burst
		return
	}
	if elapsed := now.Sub(s.last).Seconds(); elapsed > 0 && s.tokens < b.burst {
		gained := elapsed * b.rate
		if nearest := math.Round(gained); math.Abs(gained-nearest) < 1e-9 {
			gained = nearest
		}
		s.tokens += gained
		if s.tokens > b.burst {
			s.tokens = b.burst
		}
	}
	s.last = now
}

// refillEpsilon é a margem da comparação de token inteiro. Precisa ser maior
// que o erro de arredondamento (~1e-16) e menor que qualquer fração real de
// token (0.5 fica longe de 1). 1e-9 é suficiente e não afeta frações.
const refillEpsilon = 1e-9

// Allow consome um token e diz se passou.
func (b *Bucket) Allow(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.state[key]
	if s == nil {
		s = &bucketState{}
		b.state[key] = s
	}
	b.refill(s, b.now())
	// Margem só na comparação: arredondamento de fronteira exata (200ms em 10/s
	// devolve 1.9999999… = 0.99999999…) não pode negar o token; 0.5 continua 0.5.
	if s.tokens < 1-refillEpsilon {
		return false
	}
	s.tokens--
	if s.tokens < 0 {
		s.tokens = 0
	}
	return true
}

// Remaining devolve os tokens inteiros disponíveis e o instante da última visita.
func (b *Bucket) Remaining(key string) (int, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.state[key]
	if s == nil {
		return int(b.burst), b.now()
	}
	b.refill(s, b.now())
	return int(s.tokens), s.last
}

// RetryAfter diz quanto falta para o próximo token inteiro.
func (b *Bucket) RetryAfter(key string) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.state[key]
	if s == nil {
		return 0
	}
	b.refill(s, b.now())
	if s.tokens >= 1 {
		return 0
	}
	missing := 1 - s.tokens
	secs := missing / b.rate
	if secs <= 0 {
		return 0
	}
	return time.Duration(secs * float64(time.Second)).Round(time.Millisecond)
}

// Rate e Burst expõem a configuração para os headers de limite.
func (b *Bucket) Rate() int  { return int(b.rate) }
func (b *Bucket) Burst() int { return int(b.burst) }
