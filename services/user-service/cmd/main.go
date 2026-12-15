package main

import (
	"context"
	"log"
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

	userpb "drop-platform/pkg/pb/user"
	"drop-platform/services/user-service/internal/repository"
	"drop-platform/services/user-service/internal/service"
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// normalizeAddr приводит ":50051" и "50051" к виду, который принимает net.Listen.
func normalizeAddr(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.Contains(v, ":") {
		return v
	}
	return ":" + v
}

// startHealthServer поднимает HTTP-сервер для docker healthcheck: /live и /ready.
func startHealthServer(addr string) *http.Server {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}
	mux.HandleFunc("/live", ok)
	mux.HandleFunc("/ready", ok)

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("user-service health server listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("health server: %v", err)
		}
	}()
	return srv
}

func main() {
	dbURL := getenv("DATABASE_URL", getenv("DB_DSN", "postgres://drop:drop@localhost:5432/drop_platform?sslmode=disable"))
	addr := normalizeAddr(getenv("USER_GRPC_LISTEN", getenv("PORT", "50051")))
	secret := getenv("JWT_SECRET", "super-secret-key")
	redisAddr := getenv("REDIS_ADDR", "localhost:6379")
	metricsAddr := normalizeAddr(getenv("METRICS_ADDR", ":8081"))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	healthSrv := startHealthServer(metricsAddr)

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis ping: %v", err)
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	svc := service.New(repository.NewPostgres(pool), repository.NewRedis(rdb), secret)
	userpb.RegisterUserServiceServer(srv, service.NewGRPCServer(svc))

	go func() { <-ctx.Done(); srv.GracefulStop() }()
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := healthSrv.Shutdown(shCtx); err != nil {
			log.Printf("health server shutdown: %v", err)
		}
	}()
	log.Printf("user-service listening on %s", addr)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
