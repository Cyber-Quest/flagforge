package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Cyber-Quest/flagforge/internal/auth"
	"github.com/Cyber-Quest/flagforge/internal/httpapi"
	"github.com/Cyber-Quest/flagforge/internal/telemetry"
)

func main() {
	addr := os.Getenv("PORT")
	if addr == "" {
		addr = "8080"
	}

	kr, err := auth.ParseKeyring(os.Getenv("FLAGFORGE_API_KEYS"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "flagforge: FLAGFORGE_API_KEYS: %v\n", err)
		os.Exit(1)
	}
	if len(kr.Labels()) == 0 {
		fmt.Fprintln(os.Stderr, "flagforge: defina FLAGFORGE_API_KEYS (ex.: admin:*:uma-chave-longa)")
		os.Exit(1)
	}

	// Cache local com TTL (FLAG-14): a avaliação não consulta o banco por request.
	cacheTTL := 30 * time.Second
	if v := os.Getenv("FLAGFORGE_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cacheTTL = d
		}
	}

	// Persistência: Postgres quando FLAGFORGE_DATABASE_URL está definido;
	// MemRepo caso contrário (modo de desenvolvimento sem banco).
	var srv *httpapi.Server
	if dsn := os.Getenv("FLAGFORGE_DATABASE_URL"); dsn != "" {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "flagforge: abrir banco: %v\n", err)
			os.Exit(1)
		}
		// Em deploy (Vercel + Supabase) o banco é alcançado por um pooler, que
		// tem limite de conexões e não gosta de pool ilimitado: cada instância
		// da API seguraria conexões demais. Num servidor long-running (compose)
		// o mesmo limite é folgado.
		db.SetMaxOpenConns(dbMaxConns())
		db.SetMaxIdleConns(2)
		db.SetConnMaxLifetime(30 * time.Minute)
		if err := httpapi.Migrate(db); err != nil {
			fmt.Fprintf(os.Stderr, "flagforge: migração: %v\n", err)
			os.Exit(1)
		}
		srv = httpapi.NewServer(httpapi.NewPostgresRepo(db)).
			WithAuth(kr).
			WithAudit(httpapi.NewPostgresAudit(db)).
			WithRateLimit(rateLimit()).
			WithCache(httpapi.NewCacheFor(httpapi.NewPostgresRepo(db), cacheTTL))
	} else {
		log.Println("flagforge: FLAGFORGE_DATABASE_URL ausente — usando repositório em memória")
		repo := httpapi.NewMemRepo()
		srv = httpapi.NewServer(repo).
			WithAuth(kr).
			WithAudit(httpapi.NewMemAudit()).
			WithRateLimit(rateLimit()).
			WithCache(httpapi.NewCacheFor(repo, cacheTTL))
	}

	// Tracing OTLP (FLAG-20). Desligado quando FLAGFORGE_OTEL_ENDPOINT não existe.
	tp, shutdownTracing, err := telemetry.Setup(context.Background())
	if err != nil {
		log.Printf("flagforge: tracing: %v", err)
	}
	if tp != nil {
		srv = srv.WithTracerProvider(tp)
		log.Println("flagforge: tracing OTLP ligado")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(ctx)
	}()

	server := &http.Server{
		Addr:              ":" + addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("flagforge: %v", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
