package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"promptcraft/backend/db"
	"promptcraft/backend/server"
)

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func run(ctx context.Context) error {
	addr := env("SERVER_ADDR", "127.0.0.1:"+env("PORT", "8082"))
	seed, err := strconv.ParseInt(env("SEED", "42"), 10, 64)
	if err != nil {
		return fmt.Errorf("SEED: %w", err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	database, err := db.Open(env("DB_PATH", "promptcraft-dev.db"))
	if err != nil {
		return err
	}
	defer database.Close()
	app, err := server.New(database, []byte(os.Getenv("JWT_SECRET")), seed)
	if err != nil {
		return fmt.Errorf("loading world: %w", err)
	}
	srv := http.Server{Handler: app.Handler(env("STATIC_DIR", "../frontend/dist")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln); stop() }()
	slog.Info("listening", "address", ln.Addr())
	runErr := app.Run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stopErr := srv.Shutdown(shutdown)
	serveErr := <-served
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(runErr, stopErr, serveErr)
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
