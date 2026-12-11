package node

import (
	"sync"
)

type mappy map[string]bool

func IsInMappy(item string, mp mappy) bool {
	if _, ok := mp[item]; ok {
		return true
	}
	return false
}

var virtIdx = mappy{"size": true}

var (
	LockMgr = NewLocker()
)

// Locker hands out one mutex per node id, so that two requests modifying the
// same node exclude each other while requests for different nodes proceed in
// parallel. It replaces a single server-wide semaphore; see nodeLock below for
// why the registry is reference counted rather than left to grow.
type Locker struct {
	mu    sync.Mutex //guards nodes
	nodes map[string]*nodeLock
}

// nodeLock is the mutex for one node plus the number of requests currently
// holding or waiting for it. The entry is dropped when the count reaches zero,
// so a long-lived server does not accumulate one entry per node it has ever
// seen. Dropping it is safe precisely because a waiter has already been counted
// before it blocks: a count of zero means nobody else can be holding a pointer
// to this nodeLock.
type nodeLock struct {
	mu   sync.Mutex
	refs int
}

func NewLocker() *Locker {
	return &Locker{
		nodes: map[string]*nodeLock{},
	}
}

// LockNode blocks until no other request holds the lock for this node id.
func (l *Locker) LockNode(id string) {
	l.mu.Lock()
	nl, ok := l.nodes[id]
	if !ok {
		nl = &nodeLock{}
		l.nodes[id] = nl
	}
	nl.refs += 1
	l.mu.Unlock()
	nl.mu.Lock()
}

// UnlockNode releases the lock taken by LockNode. Unlocking a node that is not
// locked is a no-op rather than a panic, matching the old semaphore's tolerance
// of an unbalanced call.
func (l *Locker) UnlockNode(id string) {
	l.mu.Lock()
	nl, ok := l.nodes[id]
	if !ok {
		l.mu.Unlock()
		return
	}
	nl.refs -= 1
	if nl.refs <= 0 {
		delete(l.nodes, id)
	}
	l.mu.Unlock()
	nl.mu.Unlock()
}
