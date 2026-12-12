package main

import (
	"os"
	"strconv"

	"github.com/Cyber-Quest/flagforge/internal/ratelimit"
)

// rateLimit lê a configuração do token bucket: FLAGFORGE_RATE (tokens/s) e
// FLAGFORGE_BURST (rajada). Defaults: 60/s com rajada de 120.
func rateLimit() *ratelimit.Bucket {
	rate := envInt("FLAGFORGE_RATE", 60)
	burst := envInt("FLAGFORGE_BURST", 120)
	return ratelimit.New(rate, burst, nil)
}

func envInt(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}
