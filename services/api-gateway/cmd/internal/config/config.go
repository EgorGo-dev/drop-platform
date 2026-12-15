package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr       string
	UserGRPCAddr   string
	DropGRPCAddr   string
	UserGRPCListen string
	DropGRPCListen string
	MetricsAddr    string
	AppVersion     string
	ShutdownGrace  time.Duration

	JWTSecret  string
	JWTTTL     time.Duration
	AdminToken string

	// Хранилища.
	DBDSN         string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	KafkaBrokers  []string
	KafkaTopic    string

	RequestTimeout  time.Duration
	RetryAttempts   int
	RetryBaseDelay  time.Duration
	RetryMaxDelay   time.Duration
	CircuitFailures int
	CircuitCooldown time.Duration

	ReservationTTL    time.Duration
	ReaperInterval    time.Duration
	SchedulerInterval time.Duration
	DropsCacheTTL     time.Duration
	CodeLength        int

	LogLevel string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:       env("HTTP_ADDR", ":8080"),
		UserGRPCAddr:   env("USER_GRPC_ADDR", "localhost:50051"),
		DropGRPCAddr:   env("DROP_GRPC_ADDR", "localhost:50052"),
		UserGRPCListen: env("USER_GRPC_LISTEN", ":50051"),
		DropGRPCListen: env("DROP_GRPC_LISTEN", ":50052"),
		MetricsAddr:    env("METRICS_ADDR", ":8081"),
		AppVersion:     env("APP_VERSION", "dev"),
		ShutdownGrace:  envDuration("SHUTDOWN_GRACE", 10*time.Second),

		JWTSecret:  env("JWT_SECRET", "dev-secret-change-me-please"),
		JWTTTL:     envDuration("JWT_TTL", 24*time.Hour),
		AdminToken: env("ADMIN_TOKEN", "dev-admin-token"),

		DBDSN:         env("DB_DSN", "postgres://drop:drop@localhost:5432/drop_platform?sslmode=disable"),
		RedisAddr:     env("REDIS_ADDR", "localhost:6379"),
		RedisPassword: env("REDIS_PASSWORD", ""),
		RedisDB:       envInt("REDIS_DB", 0),
		KafkaBrokers:  splitList(env("KAFKA_BROKERS", "localhost:9092")),
		KafkaTopic:    env("KAFKA_TOPIC", "drop-events"),

		RequestTimeout:  envDuration("REQUEST_TIMEOUT", 2*time.Second),
		RetryAttempts:   envInt("RETRY_ATTEMPTS", 3),
		RetryBaseDelay:  envDuration("RETRY_BASE_DELAY", 100*time.Millisecond),
		RetryMaxDelay:   envDuration("RETRY_MAX_DELAY", 1*time.Second),
		CircuitFailures: envInt("CIRCUIT_FAILURES", 5),
		CircuitCooldown: envDuration("CIRCUIT_COOLDOWN", 10*time.Second),

		ReservationTTL:    envDuration("RESERVATION_TTL", 2*time.Minute),
		ReaperInterval:    envDuration("REAPER_INTERVAL", 10*time.Second),
		SchedulerInterval: envDuration("SCHEDULER_INTERVAL", 5*time.Second),
		DropsCacheTTL:     envDuration("DROPS_CACHE_TTL", 30*time.Second),
		CodeLength:        envInt("CODE_LENGTH", 8),

		LogLevel: env("LOG_LEVEL", "info"),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return fmt.Errorf("config: HTTP_ADDR пуст")
	}
	if len(c.JWTSecret) < 16 {
		return fmt.Errorf("config: JWT_SECRET должен быть не короче 16 символов")
	}
	if c.JWTTTL <= 0 {
		return fmt.Errorf("config: JWT_TTL должен быть больше нуля")
	}
	if c.RequestTimeout <= 0 {
		return fmt.Errorf("config: REQUEST_TIMEOUT должен быть больше нуля")
	}
	if c.RetryAttempts < 1 {
		return fmt.Errorf("config: RETRY_ATTEMPTS должен быть >= 1")
	}
	if c.RetryBaseDelay < 0 || c.RetryMaxDelay < c.RetryBaseDelay {
		return fmt.Errorf("config: RETRY_MAX_DELAY должен быть >= RETRY_BASE_DELAY")
	}
	if c.CircuitFailures < 1 {
		return fmt.Errorf("config: CIRCUIT_FAILURES должен быть >= 1")
	}
	if c.CircuitCooldown <= 0 {
		return fmt.Errorf("config: CIRCUIT_COOLDOWN должен быть больше нуля")
	}
	if c.ReservationTTL <= 0 {
		return fmt.Errorf("config: RESERVATION_TTL должен быть больше нуля")
	}
	if c.CodeLength < 4 || c.CodeLength > 32 {
		return fmt.Errorf("config: CODE_LENGTH должен быть в диапазоне 4..32")
	}
	if len(c.KafkaBrokers) == 0 {
		return fmt.Errorf("config: KAFKA_BROKERS пуст")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: неизвестный LOG_LEVEL %q", c.LogLevel)
	}
	return nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
