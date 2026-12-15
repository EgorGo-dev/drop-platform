package main

import (
	"context"
	droppb "drop-platform/pkg/pb/drop"
	"drop-platform/services/api-gateway/cmd/internal/auth"
	"drop-platform/services/api-gateway/cmd/internal/config"
	gateway2 "drop-platform/services/api-gateway/cmd/internal/gateway"
	"drop-platform/services/api-gateway/cmd/internal/health"
	"drop-platform/services/api-gateway/cmd/internal/logging"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	userpb "drop-platform/pkg/pb/user"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api-gateway:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	userConn, err := dial(cfg.UserGRPCAddr)
	if err != nil {
		return fmt.Errorf("подключиться к user-service: %w", err)
	}
	defer func() { _ = userConn.Close() }()

	dropConn, err := dial(cfg.DropGRPCAddr)
	if err != nil {
		return fmt.Errorf("подключиться к drop-service: %w", err)
	}
	defer func() { _ = dropConn.Close() }()

	opts := gateway2.Options{
		RequestTimeout:  cfg.RequestTimeout,
		RetryAttempts:   cfg.RetryAttempts,
		RetryBaseDelay:  cfg.RetryBaseDelay,
		RetryMaxDelay:   cfg.RetryMaxDelay,
		CircuitFailures: cfg.CircuitFailures,
		CircuitCooldown: cfg.CircuitCooldown,
		AdminToken:      cfg.AdminToken,
		AppName:         "api-gateway",
		AppVersion:      cfg.AppVersion,
	}
	srv := gateway2.NewServer(opts, userpb.NewUserServiceClient(userConn), droppb.NewDropServiceClient(dropConn), auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL), log)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	health.Start(ctx, cfg.MetricsAddr, cfg.AppVersion, log)
	log.Info("api-gateway запущен", "addr", cfg.HTTPAddr)

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpServer.ListenAndServe() }()

	select {
	case <-ctx.Done():
		log.Info("получен сигнал остановки")
	case err := <-serveErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}

func dial(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}
