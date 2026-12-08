// Command server runs the shop game HTTP server.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"shopgame/internal/api"
	"shopgame/internal/obs"
	"shopgame/internal/store"
	"shopgame/internal/web"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", filepath.Join("data", "game.db"), "SQLite database path")
	reset := flag.Bool("reset", false, "reset the game before starting")
	flag.Parse()

	logger := obs.NewLogger(slog.LevelInfo)
	metrics := obs.NewMetrics()
	ctx := context.Background()

	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o750); err != nil {
		logger.Error("create data directory", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		logger.Error("open store", "err", err)
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	if *reset {
		if err := st.ResetGame(ctx); err != nil {
			logger.Error("reset game", "err", err)
			os.Exit(1)
		}
		logger.Info("game reset to initial state")
	}

	apiHandler := api.New(st, logger, metrics)
	root := http.NewServeMux()
	root.Handle("/api/", apiHandler)
	root.Handle("/healthz", apiHandler)
	root.Handle("/metrics", metrics.Handler())
	root.Handle("/", web.Handler())

	srv := &http.Server{
		Addr:              *addr,
		Handler:           obs.Middleware(logger, metrics, root),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("shop-game listening", "addr", *addr, "db", *dbPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown", "err", err)
	}
}
