package gateway

import (
	"context"
	resilience2 "drop-platform/services/api-gateway/cmd/internal/resilience"
	"errors"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Invoker
type Invoker struct {
	timeout    time.Duration
	retry      resilience2.RetryConfig
	threshold  int
	cooldown   time.Duration
	appName    string
	appVersion string

	mu       sync.Mutex
	breakers map[string]*resilience2.Breaker
}

func NewInvoker(opts Options) *Invoker {
	return &Invoker{
		timeout: opts.RequestTimeout,
		retry: resilience2.RetryConfig{
			Attempts:    opts.RetryAttempts,
			BaseDelay:   opts.RetryBaseDelay,
			MaxDelay:    opts.RetryMaxDelay,
			Jitter:      0.2,
			ShouldRetry: resilience2.GRPCRetryable,
		},
		threshold:  opts.CircuitFailures,
		cooldown:   opts.CircuitCooldown,
		appName:    opts.AppName,
		appVersion: opts.AppVersion,
		breakers:   make(map[string]*resilience2.Breaker),
	}
}

// Do
func (i *Invoker) Do(ctx context.Context, key string, fn func(context.Context) error) error {
	ctx = withOutgoingMetadata(ctx, i.appName, i.appVersion)

	err := i.breaker(key).Execute(func() error {
		return resilience2.Do(ctx, i.retry, func(ctx context.Context) error {
			callCtx, cancel := context.WithTimeout(ctx, i.timeout)
			defer cancel()
			return fn(callCtx)
		})
	})
	if errors.Is(err, resilience2.ErrCircuitOpen) {
		return status.Error(codes.Unavailable, "сервис временно недоступен, попробуйте позже")
	}
	return err
}

func (i *Invoker) breaker(key string) *resilience2.Breaker {
	i.mu.Lock()
	defer i.mu.Unlock()
	b, ok := i.breakers[key]
	if !ok {
		b = resilience2.NewBreaker(i.threshold, i.cooldown)
		i.breakers[key] = b
	}
	return b
}

// withOutgoingMetadata
func withOutgoingMetadata(ctx context.Context, appName, appVersion string) context.Context {
	md := metadataFromContext(ctx).Copy()
	if md == nil {
		md = metadata.MD{}
	}
	md.Set("x-o3-app-name", appName)
	md.Set("x-o3-app-version", appVersion)
	return metadata.NewOutgoingContext(ctx, md)
}
