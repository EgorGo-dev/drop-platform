package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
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
	defaultDatabaseURL = "postgres://drop:drop@localhost:5432/drop_platform?sslmode=disable"
	defaultRedisAddr   = "localhost:6379"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	grpcPort := env("GRPC_PORT", defaultGRPCPort)
	databaseURL := env("DATABASE_URL", defaultDatabaseURL)
	redisAddr := env("REDIS_ADDR", defaultRedisAddr)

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

	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		fail(logger, "failed to listen on port "+grpcPort, err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterDropServiceServer(grpcServer, srv)

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			fail(logger, "grpc server failed", err)
		}
	}()
	logger.Info("drop-service gRPC server started", "port", grpcPort, "redis", redisAddr)

	cleanerCtx, stopCleaner := context.WithCancel(context.Background())
	defer stopCleaner()
	go svc.StartReservationCleaner(cleanerCtx, 30*time.Second)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	stopCleaner()
	grpcServer.GracefulStop()
	db.Close()
	if err := rdb.Close(); err != nil {
		logger.Warn("failed to close redis client", "error", err)
	}
	logger.Info("server stopped")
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
