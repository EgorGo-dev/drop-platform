package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	pb "drop-platform/pkg/pb/drop"
	"drop-platform/services/drop-service/internal/broker"
	"drop-platform/services/drop-service/internal/repository"
	"drop-platform/services/drop-service/internal/service"
	grpctransport "drop-platform/services/drop-service/internal/transport/grpc"
)

const (
	defaultGRPCPort    = "50052"
	defaultMetricsAddr = ":8081"
	defaultDatabaseURL = "postgres://drop:drop@localhost:5432/drop_platform?sslmode=disable"
	defaultRedisAddr   = "localhost:6379"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// Порт gRPC можно задать как DROP_GRPC_LISTEN (":50052"), так и GRPC_PORT ("50052").
	grpcAddr := normalizeAddr(env("DROP_GRPC_LISTEN", env("GRPC_PORT", defaultGRPCPort)))
	databaseURL := env("DATABASE_URL", env("DB_DSN", defaultDatabaseURL))
	redisAddr := env("REDIS_ADDR", defaultRedisAddr)
	metricsAddr := normalizeAddr(env("METRICS_ADDR", defaultMetricsAddr))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		fail(logger, "failed to create postgres pool", err)
	}
	if err := db.Ping(ctx); err != nil {
		fail(logger, "failed to ping postgres", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		fail(logger, "failed to ping redis", err)
	}

	repo := repository.NewDropRepository(db)
	cache := repository.NewDropCache(rdb)
	publisher := broker.NewPublisherFromEnv()
	defer publisher.Close()
	svc := service.NewDropService(repo, cache, publisher)
	srv := grpctransport.NewDropGRPCServer(svc)

	healthServer := startHealthServer(logger, metricsAddr)

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		fail(logger, "failed to listen on "+grpcAddr, err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterDropServiceServer(grpcServer, srv)

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			fail(logger, "grpc server failed", err)
		}
	}()
	logger.Info("drop-service gRPC server started", "addr", grpcAddr, "redis", redisAddr)

	cleanerCtx, stopCleaner := context.WithCancel(context.Background())
	defer stopCleaner()
	go svc.StartReservationCleaner(cleanerCtx, 30*time.Second)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	stopCleaner()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := healthServer.Shutdown(shutdownCtx); err != nil {
		logger.Warn("failed to shutdown health server", "error", err)
	}
	grpcServer.GracefulStop()
	db.Close()
	if err := rdb.Close(); err != nil {
		logger.Warn("failed to close redis client", "error", err)
	}
	logger.Info("server stopped")
}

// startHealthServer поднимает HTTP-сервер для docker healthcheck: /live и /ready.
func startHealthServer(logger *slog.Logger, addr string) *http.Server {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}
	mux.HandleFunc("/live", ok)
	mux.HandleFunc("/ready", ok)

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		logger.Info("drop-service health server started", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("health server failed", "error", err)
		}
	}()

	return srv
}

func normalizeAddr(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return v
	}
	if strings.Contains(v, ":") {
		return v
	}

	return ":" + v
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}

	return fallback
}

func fail(logger *slog.Logger, msg string, err error) {
	logger.Error(msg, "error", err)
	os.Exit(1)
}
