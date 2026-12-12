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

	// Persistência: Postgres quando FLAGFORGE_DATABASE_URL está definido;
	// MemRepo caso contrário (modo de desenvolvimento sem banco).
	var srv *httpapi.Server
	if dsn := os.Getenv("FLAGFORGE_DATABASE_URL"); dsn != "" {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "flagforge: abrir banco: %v\n", err)
			os.Exit(1)
		}
		if err := httpapi.Migrate(db); err != nil {
			fmt.Fprintf(os.Stderr, "flagforge: migração: %v\n", err)
			os.Exit(1)
		}
		srv = httpapi.NewServer(httpapi.NewPostgresRepo(db)).
			WithAuth(kr).
			WithAudit(httpapi.NewPostgresAudit(db)).
			WithRateLimit(rateLimit())
	} else {
		log.Println("flagforge: FLAGFORGE_DATABASE_URL ausente — usando repositório em memória")
		srv = httpapi.NewServer(httpapi.NewMemRepo()).
			WithAuth(kr).
			WithAudit(httpapi.NewMemAudit()).
			WithRateLimit(rateLimit())
	}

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
