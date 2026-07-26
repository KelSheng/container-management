package lock_test

import (
	"sync"
	"testing"

	"container-mgmt/internal/pkg/lock"
)

func TestKeyedMutex_TryLock_SameKeyConflicts(t *testing.T) {
	m := lock.New[string]()

	if !m.TryLock("a") {
		t.Fatal("first TryLock(a) should succeed")
	}
	if m.TryLock("a") {
		t.Fatal("second TryLock(a) should fail while first is held")
	}

	m.Unlock("a")
	if !m.TryLock("a") {
		t.Fatal("TryLock(a) should succeed again after Unlock")
	}
}

func TestKeyedMutex_DifferentKeysDoNotConflict(t *testing.T) {
	m := lock.New[string]()

	if !m.TryLock("a") {
		t.Fatal("TryLock(a) should succeed")
	}
	if !m.TryLock("b") {
		t.Fatal("TryLock(b) should succeed even though a is held")
	}
}

func TestKeyedMutex_UnlockOfUnlockedKeyPanics(t *testing.T) {
	m := lock.New[string]()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic unlocking a key that was never locked")
		}
	}()
	m.Unlock("never-locked")
}

func TestKeyedMutex_ConcurrentTryLockOnlyOneWinner(t *testing.T) {
	m := lock.New[int]()
	const attempts = 50

	var wins int32
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			defer wg.Done()
			if m.TryLock(1) {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if wins != 1 {
		t.Errorf("winners = %d, want exactly 1 (rest should have found it busy)", wins)
	}
}
