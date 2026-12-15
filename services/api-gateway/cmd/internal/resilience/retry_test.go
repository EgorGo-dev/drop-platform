package resilience

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDoSuccessFirstTry(t *testing.T) {
	calls := 0
	err := Do(context.Background(), RetryConfig{Attempts: 3}, func(context.Context) error {
		calls++
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestDoRetriesThenSucceeds(t *testing.T) {
	calls := 0
	err := Do(context.Background(), RetryConfig{
		Attempts:  4,
		BaseDelay: time.Millisecond,
		MaxDelay:  2 * time.Millisecond,
	}, func(context.Context) error {
		calls++
		if calls < 3 {
			return errors.New("временная ошибка")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestDoReturnsLastErrorAfterAttempts(t *testing.T) {
	calls := 0
	sentinel := errors.New("boom")
	err := Do(context.Background(), RetryConfig{Attempts: 3, BaseDelay: time.Millisecond}, func(context.Context) error {
		calls++
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestDoDoesNotRetryNonRetryable(t *testing.T) {
	calls := 0
	errInvalid := status.Error(codes.InvalidArgument, "плохой ввод")
	got := Do(context.Background(), RetryConfig{
		Attempts:    5,
		BaseDelay:   time.Millisecond,
		ShouldRetry: GRPCRetryable,
	}, func(context.Context) error {
		calls++
		return errInvalid
	})
	if status.Code(got) != codes.InvalidArgument {
		t.Fatalf("err = %v", got)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestDoRetriesUnavailable(t *testing.T) {
	calls := 0
	_ = Do(context.Background(), RetryConfig{
		Attempts:    3,
		BaseDelay:   time.Millisecond,
		ShouldRetry: GRPCRetryable,
	}, func(context.Context) error {
		calls++
		return status.Error(codes.Unavailable, "нет соединения")
	})
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestDoStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	err := Do(ctx, RetryConfig{Attempts: 10, BaseDelay: 50 * time.Millisecond}, func(context.Context) error {
		calls++
		cancel()
		return errors.New("ошибка")
	})
	if !errors.Is(err, context.Canceled) {
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestDoValueReturnsValue(t *testing.T) {
	got, err := DoValue(context.Background(), RetryConfig{Attempts: 1}, func(context.Context) (string, error) {
		return "ok", nil
	})
	if err != nil || got != "ok" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestBackoffExponentialAndCapped(t *testing.T) {
	cfg := RetryConfig{BaseDelay: 100 * time.Millisecond, MaxDelay: 250 * time.Millisecond}
	if d := backoff(cfg, 1); d != 100*time.Millisecond {
		t.Errorf("attempt 1: %v", d)
	}
	if d := backoff(cfg, 2); d != 200*time.Millisecond {
		t.Errorf("attempt 2: %v", d)
	}
	if d := backoff(cfg, 3); d != 250*time.Millisecond {
		t.Errorf("attempt 3: %v", d)
	}
	if d := backoff(cfg, 10); d != 250*time.Millisecond {
		t.Errorf("attempt 10: %v", d)
	}
}

func TestGRPCRetryable(t *testing.T) {
	retryable := []codes.Code{codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Aborted, codes.Internal}
	for _, code := range retryable {
		if !GRPCRetryable(status.Error(code, "x")) {
			t.Errorf("%s должно повторяться", code)
		}
	}
	terminal := []codes.Code{codes.InvalidArgument, codes.NotFound, codes.PermissionDenied, codes.Unauthenticated}
	for _, code := range terminal {
		if GRPCRetryable(status.Error(code, "x")) {
			t.Errorf("%s не должно повторяться", code)
		}
	}
	if !GRPCRetryable(errors.New("обычная ошибка")) {
		// status.Code(не-status) = Unknown, а Unknown считается временной.
		t.Error("обычная ошибка должна считаться повторяемой")
	}
}
