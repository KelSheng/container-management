// Package lock provides an in-process mutex keyed by an arbitrary comparable
// value, used to serialize concurrent operations against the same logical
// resource (e.g. "don't let start and remove race on the same container").
package lock

import "sync"

type entry struct {
	mu       sync.Mutex
	refCount int
}

// KeyedMutex hands out a distinct lock per key. Locking two different keys
// never blocks each other; locking the same key from two goroutines
// serializes them (or, via TryLock, tells the caller the resource is busy).
//
// It is safe for concurrent use by multiple goroutines.
type KeyedMutex[K comparable] struct {
	mu      sync.Mutex
	entries map[K]*entry
}

func New[K comparable]() *KeyedMutex[K] {
	return &KeyedMutex[K]{entries: make(map[K]*entry)}
}

// TryLock attempts to acquire the lock for key without blocking. It reports
// whether the lock was acquired; on success, the caller must call Unlock(key)
// exactly once to release it.
func (m *KeyedMutex[K]) TryLock(key K) bool {
	e := m.acquireEntry(key)
	if e.mu.TryLock() {
		return true
	}
	m.releaseEntry(key, e)
	return false
}

// Unlock releases a lock previously acquired with TryLock.
func (m *KeyedMutex[K]) Unlock(key K) {
	m.mu.Lock()
	e, ok := m.entries[key]
	m.mu.Unlock()
	if !ok {
		panic("lock: Unlock of unlocked key")
	}
	e.mu.Unlock()
	m.releaseEntry(key, e)
}

// acquireEntry returns the entry for key, creating it and bumping its
// refcount so it isn't garbage-collected out from under a concurrent locker.
func (m *KeyedMutex[K]) acquireEntry(key K) *entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		e = &entry{}
		m.entries[key] = e
	}
	e.refCount++
	return e
}

// releaseEntry drops a reference taken by acquireEntry, removing the entry
// from the map once nothing references it so the map doesn't grow unbounded.
func (m *KeyedMutex[K]) releaseEntry(key K, e *entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.refCount--
	if e.refCount == 0 {
		delete(m.entries, key)
	}
}
