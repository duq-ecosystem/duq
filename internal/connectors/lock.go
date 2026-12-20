package connectors

import "sync"

// keyedLock holds a lock of one slot for every name. A lock is never deleted, so that a waiter on it and a newcomer
// hold the same one: it keeps one small lock for every name used in the process. A slot is a channel, so that a
// waiter is durably blocked in a bubble of testing/synctest.
type keyedLock struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
}

// under runs f holding the lock of name.
func (k *keyedLock) under(name string, f func() error) error {
	lock := k.lock(name)
	lock <- struct{}{}
	defer func() { <-lock }()
	return f()
}

// lock returns the lock of name.
func (k *keyedLock) lock(name string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.locks == nil {
		k.locks = map[string]chan struct{}{}
	}
	lock, ok := k.locks[name]
	if !ok {
		lock = make(chan struct{}, 1)
		k.locks[name] = lock
	}
	return lock
}
