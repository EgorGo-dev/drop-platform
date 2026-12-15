package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.RetryAttempts != 3 {
		t.Errorf("RetryAttempts = %d", cfg.RetryAttempts)
	}
	if cfg.RequestTimeout != 2*time.Second {
		t.Errorf("RequestTimeout = %v", cfg.RequestTimeout)
	}
	if len(cfg.KafkaBrokers) != 1 || cfg.KafkaBrokers[0] != "localhost:9092" {
		t.Errorf("KafkaBrokers = %v", cfg.KafkaBrokers)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9999")
	t.Setenv("RETRY_ATTEMPTS", "7")
	t.Setenv("REQUEST_TIMEOUT", "350ms")
	t.Setenv("KAFKA_BROKERS", "k1:9092, k2:9092")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":9999" || cfg.RetryAttempts != 7 {
		t.Fatalf("не применились env: %+v", cfg)
	}
	if cfg.RequestTimeout != 350*time.Millisecond {
		t.Errorf("RequestTimeout = %v", cfg.RequestTimeout)
	}
	if len(cfg.KafkaBrokers) != 2 || cfg.KafkaBrokers[1] != "k2:9092" {
		t.Errorf("KafkaBrokers = %v", cfg.KafkaBrokers)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	base := func() Config {
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		return cfg
	}

	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"короткий секрет", func(c *Config) { c.JWTSecret = "short" }, "JWT_SECRET"},
		{"нулевой таймаут", func(c *Config) { c.RequestTimeout = 0 }, "REQUEST_TIMEOUT"},
		{"нет попыток", func(c *Config) { c.RetryAttempts = 0 }, "RETRY_ATTEMPTS"},
		{"плохой код", func(c *Config) { c.CodeLength = 3 }, "CODE_LENGTH"},
		{"плохой уровень логов", func(c *Config) { c.LogLevel = "verbose" }, "LOG_LEVEL"},
		{"нет брокеров", func(c *Config) { c.KafkaBrokers = nil }, "KAFKA_BROKERS"},
		{"плохой порядок задержек", func(c *Config) {
			c.RetryBaseDelay = time.Second
			c.RetryMaxDelay = time.Millisecond
		}, "RETRY_MAX_DELAY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := base()
			tt.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("ожидали ошибку")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ошибка %q не содержит %q", err, tt.want)
			}
		})
	}
}
