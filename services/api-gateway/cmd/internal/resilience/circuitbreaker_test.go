package resilience

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
}

func TestBreakerOpensAfterThreshold(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := newBreakerWithClock(3, time.Minute, clock.Now)
	boom := errors.New("boom")

	for i := 0; i < 3; i++ {
		if err := b.Execute(func() error { return boom }); !errors.Is(err, boom) {
			t.Fatalf("попытка %d: err = %v", i, err)
		}
	}
	if b.State() != StateOpen {
		t.Fatalf("state = %s, want open", b.State())
	}
	err := b.Execute(func() error {
		t.Fatal("функция не должна вызываться при открытом предохранителе")
		return nil
	})
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("err = %v, want ErrCircuitOpen", err)
	}
}

func TestBreakerHalfOpenThenClose(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := newBreakerWithClock(2, 10*time.Second, clock.Now)

	for i := 0; i < 2; i++ {
		_ = b.Execute(func() error { return errors.New("boom") })
	}
	if b.State() != StateOpen {
		t.Fatal("должен быть open")
	}

	clock.Advance(10 * time.Second)
	if b.State() != StateHalfOpen {
		t.Fatalf("state = %s, want half-open", b.State())
	}
	if err := b.Execute(func() error { return nil }); err != nil {
		t.Fatalf("проверочная попытка: %v", err)
	}
	if b.State() != StateClosed {
		t.Fatalf("state = %s, want closed", b.State())
	}
}

func TestBreakerHalfOpenFailureReopens(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := newBreakerWithClock(1, time.Second, clock.Now)

	_ = b.Execute(func() error { return errors.New("boom") })
	clock.Advance(time.Second)
	_ = b.Execute(func() error { return errors.New("ещё раз") })
	if b.State() != StateOpen {
		t.Fatalf("state = %s, want open", b.State())
	}
	clock.Advance(500 * time.Millisecond)
	if b.State() != StateOpen {
		t.Fatal("рано закрылся")
	}
}

func TestBreakerAllowsOnlyOneHalfOpenTrial(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := newBreakerWithClock(1, time.Second, clock.Now)
	_ = b.Execute(func() error { return errors.New("boom") })
	clock.Advance(time.Second)

	started := make(chan struct{})
	release := make(chan struct{})
	var errorsCount int32

	go func() {
		_ = b.Execute(func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	if err := b.Execute(func() error { return nil }); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("вторая параллельная попытка: %v", err)
	}
	close(release)
	for i := 0; i < 100 && b.State() != StateClosed; i++ {
		time.Sleep(time.Millisecond)
	}
	if atomic.LoadInt32(&errorsCount) != 0 {
		t.Fatal("не должно быть ошибок")
	}
	if b.State() != StateClosed {
		t.Fatalf("state = %s, want closed", b.State())
	}
}

func TestBreakerSuccessResetsFailures(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	b := newBreakerWithClock(2, time.Minute, clock.Now)

	_ = b.Execute(func() error { return errors.New("boom") })
	if err := b.Execute(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	_ = b.Execute(func() error { return errors.New("boom") })
	if b.State() != StateClosed {
		t.Fatalf("state = %s, want closed", b.State())
	}
}

func TestStateString(t *testing.T) {
	cases := map[State]string{
		StateClosed:   "closed",
		StateOpen:     "open",
		StateHalfOpen: "half-open",
		State(42):     "unknown",
	}
	for state, want := range cases {
		if got := state.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", state, got, want)
		}
	}
}

func TestNewBreakerDefaults(t *testing.T) {
	b := NewBreaker(0, 0)
	if b.threshold != 1 || b.cooldown != time.Second {
		t.Fatalf("defaults не применились: threshold=%d cooldown=%v", b.threshold, b.cooldown)
	}
}
