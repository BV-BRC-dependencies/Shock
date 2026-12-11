package node

import (
	"sync"
	"testing"
	"time"
)

// A lock on one node must not delay a lock on a different node. This is the
// whole point of the change: the previous implementation was a single
// server-wide semaphore, so this test would deadlock against it.
func TestLockerDoesNotSerializeDifferentNodes(t *testing.T) {
	l := NewLocker()
	l.LockNode("node-a")
	defer l.UnlockNode("node-a")

	done := make(chan bool, 1)
	go func() {
		l.LockNode("node-b")
		l.UnlockNode("node-b")
		done <- true
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("locking node-b blocked while node-a was held")
	}
}

// Two requests for the same node must exclude each other.
func TestLockerExcludesSameNode(t *testing.T) {
	l := NewLocker()
	l.LockNode("node-a")

	acquired := make(chan bool, 1)
	go func() {
		l.LockNode("node-a")
		acquired <- true
		l.UnlockNode("node-a")
	}()

	select {
	case <-acquired:
		t.Fatal("second lock on node-a was granted while the first was held")
	case <-time.After(100 * time.Millisecond):
	}

	l.UnlockNode("node-a")

	select {
	case <-acquired:
	case <-time.After(5 * time.Second):
		t.Fatal("second lock on node-a was never granted after release")
	}
}

// The registry must not keep an entry per node forever: a server that has run
// for years would otherwise hold one mutex for every node ever uploaded.
func TestLockerReleasesRegistryEntries(t *testing.T) {
	l := NewLocker()
	for i := 0; i < 100; i++ {
		id := "node-" + string(rune('a'+i%26))
		l.LockNode(id)
		l.UnlockNode(id)
	}
	l.mu.Lock()
	n := len(l.nodes)
	l.mu.Unlock()
	if n != 0 {
		t.Fatalf("registry still holds %d entries after balanced lock/unlock", n)
	}
}

// An entry must survive while another request is waiting for it, even though
// the holder releases it. Run under -race, this also covers concurrent access
// to the registry map itself -- the upstream v0.9.12 implementation this is
// modelled on reads and writes its map with no mutex at all, which is a data
// race and, since Go 1.6, a runtime throw on concurrent map writes.
func TestLockerUnderConcurrency(t *testing.T) {
	l := NewLocker()
	var wg sync.WaitGroup
	counters := make([]int, 4)
	var mu sync.Mutex

	for i := 0; i < 4; i++ {
		for j := 0; j < 50; j++ {
			wg.Add(1)
			go func(node int) {
				defer wg.Done()
				id := "node-" + string(rune('a'+node))
				l.LockNode(id)
				// Non-atomic read-modify-write: a correct lock makes it safe.
				mu.Lock()
				v := counters[node]
				mu.Unlock()
				mu.Lock()
				counters[node] = v + 1
				mu.Unlock()
				l.UnlockNode(id)
			}(i)
		}
	}
	wg.Wait()

	for i, c := range counters {
		if c != 50 {
			t.Errorf("node %d: counter = %d, want 50", i, c)
		}
	}
	l.mu.Lock()
	n := len(l.nodes)
	l.mu.Unlock()
	if n != 0 {
		t.Errorf("registry still holds %d entries after all requests finished", n)
	}
}

// Unlocking a node that was never locked must not panic; the old semaphore
// tolerated an unbalanced call and callers may still make one on an error path.
func TestLockerUnlockUnknownNodeIsNoop(t *testing.T) {
	l := NewLocker()
	l.UnlockNode("never-locked")
}
