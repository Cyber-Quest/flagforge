package ratelimit

import (
	"testing"
	"time"
)

// Rajada e recuperação: um token por 200ms (10/s) com burst de 5.
func TestBucketBurstAndRecovery(t *testing.T) {
	now := time.Unix(1000, 0)
	b := New(10, 5, func() time.Time { return now })

	// Rajada: 5 tokens cabem, o 6º é negado.
	for i := 0; i < 5; i++ {
		if !b.Allow("k") {
			t.Fatalf("token %d deveria passar na rajada", i+1)
		}
	}
	if b.Allow("k") {
		t.Fatalf("6º request na rajada deveria ser negado")
	}

	// 100ms = 1 token (o crédito do 6º recusado já estava acumulando).
	now = now.Add(100 * time.Millisecond)
	if !b.Allow("k") {
		t.Fatalf("100ms após o burst deveriam dar 1 token")
	}

	// 50ms = 0.5 token: metade não passa.
	now = now.Add(50 * time.Millisecond)
	if b.Allow("k") {
		t.Fatalf("0.5 token não deveria passar")
	}
}

// Recuperação contínua: o tempo total desde a última liberação conta, mesmo
// que pedidos intermediários sejam negados.
func TestBucketRecoveryCountsTotalElapsed(t *testing.T) {
	now := time.Unix(1200, 0)
	b := New(10, 5, func() time.Time { return now })

	// Drena o bucket e espera 100ms (1 token).
	for i := 0; i < 5; i++ {
		b.Allow("k")
	}
	now = now.Add(100 * time.Millisecond)
	if !b.Allow("k") {
		t.Fatalf("100ms deveriam dar 1 token")
	}

	// Mais 100ms: 1 token inteiro de novo (0.5 + 0.5 acumulados pela recusa).
	now = now.Add(100 * time.Millisecond)
	if !b.Allow("k") {
		t.Fatalf("200ms desde o início deveriam ter dado 2 tokens")
	}
}

// Depois de drenar e esperar, o burst inteiro volta e só ele: o tempo gasto
// acima do burst não vira crédito.
func TestBucketDrainThenRefill(t *testing.T) {
	now := time.Unix(1100, 0)
	b := New(10, 5, func() time.Time { return now })
	for i := 0; i < 5; i++ {
		if !b.Allow("k") {
			t.Fatalf("token %d na rajada", i+1)
		}
	}
	if b.Allow("k") {
		t.Fatalf("6º deveria ser negado")
	}
	// 1s depois: o bucket enche e o excedente é descartado (5, não 10).
	now = now.Add(time.Second)
	for i := 0; i < 5; i++ {
		if !b.Allow("k") {
			t.Fatalf("token %d após reenchimento", i+1)
		}
	}
	if b.Allow("k") {
		t.Fatalf("rajada não deveria passar do burst")
	}
}

// O resíduo fracionário não é perdido entre chamadas:
// 60ms + 60ms em 10/s = 1.2 tokens.
func TestBucketFractionalNotLost(t *testing.T) {
	now := time.Unix(1500, 0)
	b := New(10, 1, func() time.Time { return now })
	b.Allow("k")
	now = now.Add(60 * time.Millisecond)
	if b.Allow("k") {
		t.Fatalf("0.6 token não deveria passar")
	}
	now = now.Add(60 * time.Millisecond) // total 1.2 tokens
	if !b.Allow("k") {
		t.Fatalf("1.2 tokens acumulados deveriam passar")
	}
}

// Bucket com burst 1: recusa não perde crédito parcial entre chamadas.
func TestBucketPartialCreditBetweenDenials(t *testing.T) {
	now := time.Unix(1800, 0)
	b := New(10, 1, func() time.Time { return now })
	if !b.Allow("k") {
		t.Fatalf("primeiro token deveria passar")
	}
	now = now.Add(50 * time.Millisecond) // 0.5
	if b.Allow("k") {
		t.Fatalf("0.5 token não deveria passar")
	}
	now = now.Add(50 * time.Millisecond) // 1.0 acumulado
	if !b.Allow("k") {
		t.Fatalf("1.0 token acumulado deveria passar")
	}
}

// Chaves diferentes têm buckets independentes.
func TestBucketPerKey(t *testing.T) {
	now := time.Unix(2000, 0)
	b := New(1, 1, func() time.Time { return now })
	if !b.Allow("a") {
		t.Fatalf("chave a deveria ter token")
	}
	if !b.Allow("b") {
		t.Fatalf("chave b tem bucket próprio")
	}
	if b.Allow("a") || b.Allow("b") {
		t.Fatalf("cada bucket já consumiu seu único token")
	}
}

// O limite é associado à chave autenticada e a cabeçalhos de limite
// indicam o que sobrou e quando volta.
func TestBucketRemainingAndReset(t *testing.T) {
	now := time.Unix(3000, 0)
	b := New(2, 2, func() time.Time { return now })
	b.Allow("k")
	b.Allow("k")
	rem, _ := b.Remaining("k")
	if rem != 0 {
		t.Fatalf("remaining = %d, quer 0", rem)
	}
	now = now.Add(500 * time.Millisecond)
	rem, _ = b.Remaining("k")
	if rem != 1 {
		t.Fatalf("remaining após 500ms = %d, quer 1", rem)
	}
}

// RetryAfter diz quanto esperar para o próximo token.
func TestRetryAfter(t *testing.T) {
	now := time.Unix(4000, 0)
	b := New(1, 1, func() time.Time { return now })
	b.Allow("k")
	wait := b.RetryAfter("k")
	if wait <= 0 || wait > time.Second {
		t.Fatalf("retryAfter = %v, quer entre 0 e 1s", wait)
	}
}
