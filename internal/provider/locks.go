package provider

import "sync"

// requestLocks serializes only overlapping operations on the same durable record.
// Entries disappear after the last holder/waiter, so retained records do not grow it.
type requestLocks struct {
	mu      sync.Mutex
	entries map[string]*requestLock
}
type requestLock struct {
	mu    sync.Mutex
	users int
}

func (l *requestLocks) lock(key string) func() {
	l.mu.Lock()
	if l.entries == nil {
		l.entries = make(map[string]*requestLock)
	}
	entry := l.entries[key]
	if entry == nil {
		entry = &requestLock{}
		l.entries[key] = entry
	}
	entry.users++
	l.mu.Unlock()
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		l.mu.Lock()
		entry.users--
		if entry.users == 0 {
			delete(l.entries, key)
		}
		l.mu.Unlock()
	}
}
