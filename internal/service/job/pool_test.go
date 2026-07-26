package job_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"container-mgmt/internal/service/job"
)

func TestPool_RunsSubmittedWork(t *testing.T) {
	p := job.NewPool(2)
	var ran int32
	done := make(chan struct{})
	if err := p.Submit(func(ctx context.Context) {
		atomic.AddInt32(&ran, 1)
		close(done)
	}); err != nil {
		t.Fatalf("Submit: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("submitted work did not run in time")
	}
	if atomic.LoadInt32(&ran) != 1 {
		t.Errorf("ran = %d, want 1", ran)
	}
}

func TestPool_BoundsConcurrency(t *testing.T) {
	p := job.NewPool(2)
	var inFlight, maxInFlight int32
	var wg sync.WaitGroup
	release := make(chan struct{})

	for i := 0; i < 5; i++ {
		wg.Add(1)
		if err := p.Submit(func(ctx context.Context) {
			defer wg.Done()
			cur := atomic.AddInt32(&inFlight, 1)
			for {
				old := atomic.LoadInt32(&maxInFlight)
				if cur <= old || atomic.CompareAndSwapInt32(&maxInFlight, old, cur) {
					break
				}
			}
			<-release
			atomic.AddInt32(&inFlight, -1)
		}); err != nil {
			t.Fatalf("Submit: %v", err)
		}
	}

	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()

	if maxInFlight > 2 {
		t.Errorf("maxInFlight = %d, want <= 2 (pool size)", maxInFlight)
	}
}

func TestPool_ShutdownWaitsForInFlightWork(t *testing.T) {
	p := job.NewPool(1)
	var completed int32
	if err := p.Submit(func(ctx context.Context) {
		time.Sleep(50 * time.Millisecond)
		atomic.AddInt32(&completed, 1)
	}); err != nil {
		t.Fatalf("Submit: %v", err)
	}

	p.Shutdown(2 * time.Second)
	if atomic.LoadInt32(&completed) != 1 {
		t.Error("Shutdown returned before in-flight job completed")
	}
}

func TestPool_ShutdownCancelsContextAfterGracePeriod(t *testing.T) {
	p := job.NewPool(1)
	canceledInTime := make(chan bool, 1)
	if err := p.Submit(func(ctx context.Context) {
		select {
		case <-ctx.Done():
			canceledInTime <- true
		case <-time.After(2 * time.Second):
			canceledInTime <- false
		}
	}); err != nil {
		t.Fatalf("Submit: %v", err)
	}

	p.Shutdown(20 * time.Millisecond)
	select {
	case ok := <-canceledInTime:
		if !ok {
			t.Error("job context was not canceled after the grace period elapsed")
		}
	default:
		t.Error("Shutdown returned without the job observing cancellation")
	}
}

func TestPool_SubmitAfterShutdownFails(t *testing.T) {
	p := job.NewPool(1)
	p.Shutdown(time.Second)

	err := p.Submit(func(ctx context.Context) {})
	if !errors.Is(err, job.ErrShuttingDown) {
		t.Errorf("Submit after Shutdown error = %v, want ErrShuttingDown", err)
	}
}
