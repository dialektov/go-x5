package process

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunCompletesTasks(t *testing.T) {
	var seen atomic.Int32
	err := Run(context.Background(), 10, 3, func(context.Context, int) error {
		seen.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen.Load() != 10 {
		t.Fatalf("tasks = %d, want 10", seen.Load())
	}
}

func TestRunTimeoutStopsWorkers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	var started atomic.Bool
	err := Run(ctx, 8, 4, func(ctx context.Context, _ int) error {
		started.Store(true)
		<-ctx.Done()
		return ctx.Err()
	})
	if !started.Load() {
		t.Fatal("no task started")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunDoesNotLeakGoroutines(t *testing.T) {
	run := func() {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = Run(ctx, 20, 5, func(ctx context.Context, _ int) error {
				<-ctx.Done()
				return ctx.Err()
			})
		}()
		time.Sleep(20 * time.Millisecond)
		cancel()
		<-done
	}

	run()
	time.Sleep(30 * time.Millisecond)
	baseline := runtime.NumGoroutine()
	run()
	time.Sleep(30 * time.Millisecond)
	if got := runtime.NumGoroutine(); got > baseline {
		t.Fatalf("goroutines = %d, baseline %d", got, baseline)
	}
}

func TestRunEmpty(t *testing.T) {
	if err := Run(context.Background(), 0, 2, func(context.Context, int) error {
		t.Fatal("task should not run")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := Run(nil, 1, 0, nil); err != nil {
		t.Fatal(err)
	}
}
