package cluster

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anishathalye/porcupine"

	"kvserver-demo/internal/client"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/transport"
)

// The workloads use fewer than 100 keys and valid byte lengths. A capacity
// error is a failure, not an unconstrained transition in this per-key model.
func versionModel() porcupine.Model {
	nm := porcupine.NondeterministicModel{
		Partition: func(history []porcupine.Operation) [][]porcupine.Operation {
			byKey := make(map[string][]porcupine.Operation)
			for _, op := range history {
				key := op.Input.(kv.Command).Key
				byKey[key] = append(byKey[key], op)
			}
			keys := make([]string, 0, len(byKey))
			for key := range byKey {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			result := make([][]porcupine.Operation, 0, len(keys))
			for _, key := range keys {
				result = append(result, byKey[key])
			}
			return result
		},
		Init:  func() []any { return []any{core.VersionedValue{}} },
		Equal: func(a, b any) bool { return a.(core.VersionedValue) == b.(core.VersionedValue) },
		Step: func(state, input, output any) []any {
			st := state.(core.VersionedValue)
			in := input.(kv.Command)
			out := output.(kv.Result)
			if in.Operation == kv.Get {
				switch out.Code {
				case client.Timeout:
					return []any{st}
				case kv.NoKey:
					if st.Version == 0 {
						return []any{st}
					}
				case kv.OK:
					if st.Version > 0 && out.Value == st.Value && out.Version == st.Version {
						return []any{st}
					}
				}
				return nil
			}
			if in.Operation != kv.Put {
				return nil
			}
			next := core.VersionedValue{Value: in.Value, Version: st.Version + 1}
			matches := st.Version == in.Version && st.Version < math.MaxUint64
			switch out.Code {
			case client.Timeout:
				return []any{st} // Definitely not accepted.
			case client.WriteUnknown:
				// Keep both possible outcomes; never erase the unknown operation.
				if matches {
					return []any{st, next}
				}
				return []any{st}
			case kv.VersionConflict:
				if !matches {
					return []any{st}
				}
			case kv.OK:
				if matches && out.Value == next.Value && out.Version == next.Version {
					return []any{next}
				}
			}
			return nil
		},
		DescribeOperation: func(input, output any) string {
			in := input.(kv.Command)
			out := output.(kv.Result)
			return fmt.Sprintf("%s(%q,v=%d,bytes=%d) -> %s(v=%d,bytes=%d)", in.Operation, in.Key, in.Version, len(in.Value), out.Code, out.Version, len(out.Value))
		},
	}
	return nm.ToModel()
}

type history struct {
	mu      sync.Mutex
	start   time.Time
	ops     []porcupine.Operation
	unknown int
}

func newHistory() *history { return &history{start: time.Now()} }
func (h *history) record(ctx context.Context, c *Cluster, id int, command kv.Command) kv.Result {
	call := time.Since(h.start).Nanoseconds()
	out := c.Execute(ctx, command)
	returned := time.Since(h.start).Nanoseconds()
	h.mu.Lock()
	h.ops = append(h.ops, porcupine.Operation{ClientId: id, Input: command, Output: out.Result, Call: call, Return: returned})
	if out.Result.Code == client.WriteUnknown {
		h.unknown++
	}
	h.mu.Unlock()
	return out.Result
}
func (h *history) check(t *testing.T) {
	t.Helper()
	h.mu.Lock()
	ops := append([]porcupine.Operation(nil), h.ops...)
	unknown := h.unknown
	h.mu.Unlock()
	end := time.Since(h.start).Nanoseconds() + 1
	for i, op := range ops {
		if op.Output.(kv.Result).Code == client.WriteUnknown {
			// Accepted writes may execute after their timeout response. Keep their
			// actual return in the recorder, and check them as pending through the
			// observation horizon rather than asserting they finished at timeout.
			ops[i].Return = end
		}
	}
	model := versionModel()
	result := porcupine.CheckOperationsTimeout(model, ops, 2*time.Second)
	if result != porcupine.Ok {
		for _, op := range ops {
			t.Log(model.DescribeOperation(op.Input, op.Output))
		}
		t.Fatalf("linearizability=%s operations=%d unknown=%d; Unknown is not a pass", result, len(ops), unknown)
	}
	t.Logf("linearizability=Ok operations=%d retained unknown=%d", len(ops), unknown)
}
func TestVersionModelRetainsUnknownAndRejectsInvalidVersions(t *testing.T) {
	put := porcupine.Operation{Input: kv.Command{Operation: kv.Put, Key: "k", Value: "value"}, Output: kv.Result{Code: client.WriteUnknown}, Call: 0, Return: 10}
	for _, tc := range []struct {
		out   kv.Result
		legal bool
	}{
		{kv.Result{Code: kv.NoKey}, true}, {kv.Result{Code: kv.OK, Value: "value", Version: 1}, true},
		{kv.Result{Code: kv.OK, Value: "value", Version: 2}, false}, {kv.Result{Code: kv.OK, Value: "wrong", Version: 1}, false},
	} {
		ops := []porcupine.Operation{put, {Input: kv.Command{Operation: kv.Get, Key: "k"}, Output: tc.out, Call: 11, Return: 12}}
		got := porcupine.CheckOperationsTimeout(versionModel(), ops, time.Second)
		if (got == porcupine.Ok) != tc.legal || got == porcupine.Unknown {
			t.Fatalf("wrong model result for %+v: %s", tc, got)
		}
	}
}
func TestLinearizabilityWithConcurrentPartitionRestartAndSnapshots(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110351})
	h := newHistory()
	for _, key := range []string{"key0", "key1"} {
		if got := h.record(context.Background(), c, 0, kv.Command{Operation: kv.Put, Key: key, Value: "initial"}); got.Code != kv.OK {
			t.Fatal(got)
		}
	}
	old := leader(t, c)
	links := c.State().Network.Links
	for id := range links {
		if core.NodeID(id) != old {
			links[old][id], links[id][old] = false, false
		}
	}
	if err := c.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(context.Background(), 140*time.Millisecond)
	unknown := h.record(short, c, 0, kv.Command{Operation: kv.Put, Key: "ambiguous", Value: "may execute"})
	cancel()
	if unknown.Code != client.WriteUnknown {
		t.Fatalf("minority request not unknown: %+v", unknown)
	}
	until(t, "majority elects despite old local leader", func() bool {
		for _, n := range c.State().Nodes {
			if n.ID != old && n.Running && n.Role == core.Leader {
				return true
			}
		}
		return false
	})
	work, cancelWork := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	resume := make(chan struct{})
	var release sync.Once
	unblock := func() { release.Do(func() { close(resume) }) }
	t.Cleanup(func() { cancelWork(); unblock(); wg.Wait() })
	var progress atomic.Int32
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 18 {
				if work.Err() != nil {
					return
				}
				if i == 14 {
					select {
					case <-resume:
					case <-work.Done():
						return
					}
				}
				key := fmt.Sprintf("key%d", (worker+i)%2)
				ctx, stop := context.WithTimeout(work, 2*time.Second)
				read := h.record(ctx, c, worker+1, kv.Command{Operation: kv.Get, Key: key})
				stop()
				ctx, stop = context.WithTimeout(work, 2*time.Second)
				value := strings.Repeat("v", 1000) + fmt.Sprintf("%012d%012d", worker, i)
				h.record(ctx, c, worker+1, kv.Command{Operation: kv.Put, Key: key, Value: value, Version: read.Version})
				stop()
				progress.Add(1)
			}
		}()
	}
	until(t, "concurrent requests cross partition", func() bool { return progress.Load() >= 8 })
	if err := c.StopNode(old); err != nil {
		t.Fatal(err)
	}
	full := c.State().Network.Links
	for i := range full {
		for j := range full[i] {
			full[i][j] = true
		}
	}
	if err := c.SetLinks(full); err != nil {
		t.Fatal(err)
	}
	until(t, "workers pause at snapshot barrier", func() bool { return progress.Load() >= 56 })
	hasSnapshot := func() bool {
		for _, n := range c.State().Nodes {
			if n.Running && n.SnapshotIndex > 0 {
				return true
			}
		}
		return false
	}
	var warmVersion uint64
	for i := 0; !hasSnapshot() && i < 32; i++ {
		result := h.record(work, c, 7, kv.Command{Operation: kv.Put, Key: "warm", Value: strings.Repeat("w", 1024), Version: warmVersion})
		if result.Code != kv.OK {
			t.Fatal(result)
		}
		warmVersion = result.Version
	}
	if !hasSnapshot() {
		t.Fatal("workload did not trigger an actual snapshot")
	}
	if err := c.StartNode(old); err != nil {
		t.Fatal(err)
	}
	until(t, "restarted node installs snapshot", func() bool { return c.Stats().Nodes[old].RSM.SnapshotsInstalled > 0 })
	unblock()
	wg.Wait()
	for _, key := range []string{"key0", "key1", "ambiguous"} {
		result := h.record(work, c, 8, kv.Command{Operation: kv.Get, Key: key})
		if result.Code != kv.OK && result.Code != kv.NoKey {
			t.Fatal(result)
		}
		until(t, "replicas converge to final formal read", func() bool {
			for _, n := range c.State().Nodes {
				entry, ok := n.KV[key]
				if result.Code == kv.NoKey {
					if ok {
						return false
					}
				} else if !ok || entry.Value != result.Value || entry.Version != result.Version {
					return false
				}
			}
			return true
		})
	}
	h.check(t)
}
func TestLinearizabilityRetainsLostReplyAndLateCommit(t *testing.T) {
	var lost atomic.Bool
	c := testCluster(t, Config{Seed: 2026110352, WrapTarget: func(inner client.Target) client.Target {
		return targetFunc(func(ctx context.Context, id core.NodeID, command kv.Command) (kv.Result, error) {
			result, err := inner.Call(ctx, id, command)
			if err == nil && command.Operation == kv.Put && result.Code == kv.OK && lost.CompareAndSwap(false, true) {
				return kv.Result{}, &transport.CallError{Delivery: transport.OutcomeUnknown, Cause: context.DeadlineExceeded}
			}
			return result, err
		})
	}})
	h := newHistory()
	if result := h.record(context.Background(), c, 0, kv.Command{Operation: kv.Put, Key: "k", Value: "one"}); result.Code != client.WriteUnknown {
		t.Fatal(result)
	}
	read := h.record(context.Background(), c, 0, kv.Command{Operation: kv.Get, Key: "k"})
	if read.Code != kv.OK || read.Version != 1 {
		t.Fatal(read)
	}
	id := stopFollowers(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 140*time.Millisecond)
	pending := h.record(ctx, c, 0, kv.Command{Operation: kv.Put, Key: "k", Value: "two", Version: 1})
	cancel()
	if pending.Code != client.WriteUnknown {
		t.Fatal(pending)
	}
	for offset := 1; offset <= core.NodeCount/2; offset++ {
		if err := c.StartNode((id + core.NodeID(offset)) % core.NodeCount); err != nil {
			t.Fatal(err)
		}
	}
	until(t, "timed-out write can commit after its response", func() bool { return c.State().Nodes[id].KV["k"].Version == 2 })
	result := h.record(context.Background(), c, 0, kv.Command{Operation: kv.Get, Key: "k"})
	if result.Code != kv.OK || result.Value != "two" || result.Version != 2 {
		t.Fatal(result)
	}
	h.check(t)
}
