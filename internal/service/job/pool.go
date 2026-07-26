// Package job runs long-lived container operations (create, remove) in the
// background so HTTP handlers can return a job ID immediately instead of
// blocking on a Docker/Kubernetes call.
package job

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrShuttingDown is returned by Submit once Shutdown has been called; no
// further work is accepted after that point.
var ErrShuttingDown = errors.New("job pool is shutting down")

// Pool runs submitted functions on a bounded number of worker goroutines.
//
// Every submitted function receives a context that is canceled once
// Shutdown's grace period elapses, so in-flight runtime calls (which accept
// a context) get a chance to abort promptly instead of blocking shutdown
// indefinitely. Shutdown always waits for every submitted function to
// actually return, whether it finished naturally or aborted on cancellation,
// so no goroutine or in-progress DB write is ever abandoned mid-flight.
type Pool struct {
	ctx    context.Context
	cancel context.CancelFunc
	sem    chan struct{}

	mu       sync.Mutex
	wg       sync.WaitGroup
	shutdown bool
}

func NewPool(workers int) *Pool {
	if workers <= 0 {
		workers = 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Pool{ctx: ctx, cancel: cancel, sem: make(chan struct{}, workers)}
}

// Submit runs fn on a worker goroutine as soon as one is free. It returns
// ErrShuttingDown (without running fn) if Shutdown has already been called.
func (p *Pool) Submit(fn func(ctx context.Context)) error {
	p.mu.Lock()
	if p.shutdown {
		p.mu.Unlock()
		return ErrShuttingDown
	}
	p.wg.Add(1)
	p.mu.Unlock()

	go func() {
		defer p.wg.Done()
		p.sem <- struct{}{}
		defer func() { <-p.sem }()
		fn(p.ctx)
	}()
	return nil
}

// Shutdown stops accepting new work and waits for in-flight jobs to finish,
// up to gracePeriod. If jobs are still running when the grace period elapses,
// their contexts are canceled so well-behaved runtime calls can abort, and
// Shutdown still blocks until they actually return.
func (p *Pool) Shutdown(gracePeriod time.Duration) {
	p.mu.Lock()
	p.shutdown = true
	p.mu.Unlock()

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	timer := time.NewTimer(gracePeriod)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-timer.C:
		p.cancel()
		<-done
	}
}
