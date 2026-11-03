package storage

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	"kvserver-demo/internal/core"
)

func TestPairOwnershipAndSizes(t *testing.T) {
	var store Memory
	state, snapshot := store.Load()
	if state != nil || snapshot != nil {
		t.Fatalf("new store = %v, %v; want nil pair", state, snapshot)
	}
	if a, b := store.Sizes(); a != 0 || b != 0 {
		t.Fatalf("new store sizes = %d, %d", a, b)
	}
	state, snapshot = []byte("raft"), []byte("snapshot")
	store.Save(state, snapshot)
	state[0], snapshot[0] = 'X', 'X'
	state, snapshot = store.Load()
	if string(state) != "raft" || string(snapshot) != "snapshot" {
		t.Fatalf("Save retained caller aliases: %q, %q", state, snapshot)
	}
	if a, b := store.Sizes(); a != 4 || b != 8 {
		t.Fatalf("sizes = %d, %d; want 4, 8", a, b)
	}
	state[0], snapshot[0] = 'Y', 'Y'
	state, snapshot = store.Load()
	if string(state) != "raft" || string(snapshot) != "snapshot" {
		t.Fatalf("Load leaked store aliases: %q, %q", state, snapshot)
	}
	store.Save(nil, nil)
	state, snapshot = store.Load()
	if state != nil || snapshot != nil {
		t.Fatalf("cleared store = %v, %v", state, snapshot)
	}
	if a, b := store.Sizes(); a != 0 || b != 0 {
		t.Fatalf("cleared sizes = %d, %d", a, b)
	}
}

func TestAtomicConcurrentPairs(t *testing.T) {
	store := New()
	store.Save([]byte("initial"), []byte("initial"))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 500; i++ {
				pair := []byte(fmt.Sprintf("writer=%d generation=%d", worker, i))
				store.Save(pair, pair)
				state, snapshot := store.Load()
				if !bytes.Equal(state, snapshot) {
					t.Errorf("torn pair: %q vs %q", state, snapshot)
					return
				}
				if a, b := store.Sizes(); a != b {
					t.Errorf("torn sizes: %d vs %d", a, b)
					return
				}
				// A reader may mutate its copy concurrently with future reads.
				state[0], snapshot[0] = 'X', 'Y'
			}
		}()
	}
	close(start)
	wg.Wait()
}

func TestRestartReusesStorageAndResetAllocatesNewStorage(t *testing.T) {
	store := New()
	var firstInstance core.Storage = store
	firstInstance.Save([]byte("term=7"), []byte("applied=12"))
	// Restart only replaces the consumer, not the store.
	var restartedInstance core.Storage = store
	state, snapshot := restartedInstance.Load()
	if string(state) != "term=7" || string(snapshot) != "applied=12" {
		t.Fatalf("restart lost state: %q, %q", state, snapshot)
	}
	resetStore := New()
	state, snapshot = resetStore.Load()
	if state != nil || snapshot != nil {
		t.Fatal("new cluster inherited old state")
	}
}
