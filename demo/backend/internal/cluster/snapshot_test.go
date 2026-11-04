package cluster

import (
	"fmt"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"strings"
	"testing"
)

func fillForSnapshot(t *testing.T, c *Cluster, count int) uint64 {
	t.Helper()
	var version uint64
	for i := range count {
		value := strings.Repeat("v", 1000) + fmt.Sprintf("%024d", i)
		out := command(t, c, kv.Command{Operation: kv.Put, Key: "snapshot-key", Value: value, Version: version})
		version = out.Result.Version
	}
	return version
}
func TestAutomaticSnapshotCatchupAndAllNodeRestart(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110341})
	id := leader(t, c)
	lagger := (id + 1) % core.NodeCount
	if err := c.StopNode(lagger); err != nil {
		t.Fatal(err)
	}
	version := fillForSnapshot(t, c, 96)
	until(t, "leader creates an actual automatic snapshot", func() bool { return c.State().Nodes[id].SnapshotIndex > 0 })
	before := c.State().Nodes[id]
	if before.FirstLogIndex != before.SnapshotIndex+1 {
		t.Fatal("snapshot global indices diverged")
	}
	if err := c.StartNode(lagger); err != nil {
		t.Fatal(err)
	}
	waitReplicas(t, c, "snapshot-key", version)
	until(t, "lagger actually installs snapshot", func() bool { return c.Stats().Nodes[lagger].RSM.SnapshotsInstalled > 0 })
	out := command(t, c, kv.Command{Operation: kv.Put, Key: "snapshot-key", Value: "after install", Version: version})
	version = out.Result.Version
	waitReplicas(t, c, "snapshot-key", version)
	for node := range core.NodeCount {
		if err := c.StopNode(core.NodeID(node)); err != nil {
			t.Fatal(err)
		}
	}
	for node := range core.NodeCount {
		if err := c.StartNode(core.NodeID(node)); err != nil {
			t.Fatal(err)
		}
	}
	read := command(t, c, kv.Command{Operation: kv.Get, Key: "snapshot-key"})
	if read.Result.Value != "after install" || read.Result.Version != version {
		t.Fatalf("snapshot restart lost state: %+v", read)
	}
	waitReplicas(t, c, "snapshot-key", version)
	for _, node := range c.State().Nodes {
		if node.LastApplied < node.SnapshotIndex || node.CommitIndex < node.LastApplied {
			t.Fatalf("recovered indices=%+v", node)
		}
	}
}
func TestCorruptSnapshotFailsNodeStartupWithoutLosingRegistration(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110342})
	fillForSnapshot(t, c, 80)
	var target core.NodeID
	until(t, "follower snapshots", func() bool {
		for _, node := range c.State().Nodes {
			if node.Role != core.Leader && node.SnapshotIndex > 0 {
				target = node.ID
				return true
			}
		}
		return false
	})
	if err := c.StopNode(target); err != nil {
		t.Fatal(err)
	}
	c.mu.RLock()
	g := c.current
	c.mu.RUnlock()
	state, snapshot := g.stores[target].Load()
	g.stores[target].Save(state, []byte("corrupt RSM snapshot"))
	if err := c.StartNode(target); err == nil {
		t.Fatal("corrupt snapshot silently started empty KV")
	}
	if c.State().Nodes[target].Running {
		t.Fatal("failed node was published")
	}
	g.stores[target].Save(state, snapshot)
	if err := c.StartNode(target); err != nil {
		t.Fatalf("failed startup leaked endpoint: %v", err)
	}
	waitReplicas(t, c, "snapshot-key", 80)
}
