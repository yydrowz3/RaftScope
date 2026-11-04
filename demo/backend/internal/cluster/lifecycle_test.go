package cluster

import (
	"context"
	"runtime"
	"testing"
	"time"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
)

const tasksPerNode = 2 + 2*(core.NodeCount-1) + 2

func idle(t *testing.T, c *Cluster, expectedTasks int) {
	t.Helper()
	until(t, "owned tasks/waiters/calls return to baseline", func() bool {
		s := c.Stats()
		if s.ActiveRequests != 0 || s.Network.InFlight != 0 {
			return false
		}
		total := 0
		for _, n := range s.Nodes {
			if n.ActiveRequests != 0 || n.RSM.ActiveSubmits != 0 || n.RSM.Waiters != 0 {
				return false
			}
			total += n.RaftTasks + n.RSM.ActiveTasks
		}
		return total == expectedTasks
	})
}
func retiredIsEmpty(t *testing.T, s Stats) {
	t.Helper()
	if s.ActiveRequests != 0 || s.Network.InFlight != 0 || !s.Network.Closed {
		t.Fatalf("retired generation retained calls: %+v", s)
	}
	for _, n := range s.Nodes {
		if n.RaftTasks != 0 || n.RSM.ActiveTasks != 0 || n.ActiveRequests != 0 || n.RSM.ActiveSubmits != 0 || n.RSM.Waiters != 0 || !n.Stopped {
			t.Fatalf("retired node retained work: %+v", n)
		}
	}
}
func TestRepeatedLifecycleReleasesOwnedTasks(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110353})
	command(t, c, kv.Command{Operation: kv.Put, Key: "preserved", Value: "value"})
	waitReplicas(t, c, "preserved", 1)
	idle(t, c, core.NodeCount*tasksPerNode)
	baseline := runtime.NumGoroutine()
	for i := range 50 {
		id := core.NodeID(i % core.NodeCount)
		old := c.State().Nodes[id].InstanceID
		if err := c.StopNode(id); err != nil {
			t.Fatal(err)
		}
		idle(t, c, (core.NodeCount-1)*tasksPerNode)
		if err := c.StartNode(id); err != nil {
			t.Fatal(err)
		}
		idle(t, c, core.NodeCount*tasksPerNode)
		if c.State().Nodes[id].InstanceID == old {
			t.Fatal("repeated start reused incarnation")
		}
	}
	read := command(t, c, kv.Command{Operation: kv.Get, Key: "preserved"})
	if read.Result.Value != "value" || read.Result.Version != 1 {
		t.Fatal(read)
	}
	seen := map[string]bool{c.State().ClusterID: true}
	for i := range 20 {
		var pending <-chan Outcome
		if i%5 == 0 {
			stopFollowers(t, c)
			ch := make(chan Outcome, 1)
			pending = ch
			go func() { ch <- c.Execute(context.Background(), kv.Command{Operation: kv.Put, Key: "cancelled"}) }()
			until(t, "pending waiter for reset stress", func() bool {
				for _, n := range c.Stats().Nodes {
					if n.RSM.Waiters > 0 {
						return true
					}
				}
				return false
			})
		}
		id, err := c.Reset()
		if err != nil {
			t.Fatal(err)
		}
		if seen[id] {
			t.Fatal("reset reused cluster ID")
		}
		seen[id] = true
		if pending != nil {
			select {
			case <-pending:
			case <-time.After(time.Second):
				t.Fatal("reset leaked in-flight operation")
			}
		}
		retiredIsEmpty(t, c.LastRetired())
		idle(t, c, core.NodeCount*tasksPerNode)
	}
	c.Close()
	idle(t, c, 0)
	retiredIsEmpty(t, c.LastRetired())
	t.Logf("50 node cycles and 20 resets: owned tasks/waiters/calls zero; auxiliary goroutines baseline=%d final=%d", baseline, runtime.NumGoroutine())
}
