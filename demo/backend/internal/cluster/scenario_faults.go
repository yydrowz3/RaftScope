package cluster

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
)

func (c *Cluster) note(r *scenarioRun, summary string, message *api.LocalizedMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == r && c.current == r.g {
		c.scenarioEventLocked(api.EventScenarioStep, summary, message)
	}
}
func (c *Cluster) finalRead(ctx context.Context, r *scenarioRun, key, value string, version uint64) error {
	out, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Get, Key: key})
	if err != nil {
		return err
	}
	if out.Result.Value != value || out.Result.Version != version {
		return scenarioFailure(errors.New("最终读取与预期不一致"), msg("backend.reason.read-mismatch"))
	}
	if err := c.replicas(ctx, r, key, value, version); err != nil {
		return err
	}
	return wait(ctx, func() bool {
		state := c.State()
		index := state.Nodes[0].CommitIndex
		for _, n := range state.Nodes {
			if n.CommitIndex != index || n.LastApplied != index {
				return false
			}
		}
		return true
	})
}
func (c *Cluster) partitionScenario(r *scenarioRun) error {
	var old core.NodeID
	if err := c.step(r, "选举 Leader 并同步初始版本", msg("backend.step.elect-and-sync"), func(ctx context.Context) error {
		var err error
		old, err = c.findLeader(ctx, -1)
		if err != nil {
			return err
		}
		_, err = c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-partition", Value: "分区前", Version: 0})
		if err != nil {
			return err
		}
		return c.replicas(ctx, r, "demo-partition", "分区前", 1)
	}); err != nil {
		return err
	}
	if err := c.step(r, "双向隔离旧 Leader", msg("backend.step.isolate-leader"), func(ctx context.Context) error {
		return c.runControl(r, func(g *generation) error {
			links := fullMesh()
			for id := range links {
				if core.NodeID(id) != old {
					links[old][id] = false
					links[id][old] = false
				}
			}
			return g.net.SetLinks(links)
		})
	}); err != nil {
		return err
	}
	if err := c.step(r, "定向诊断少数派无法提交", msg("backend.step.diagnose-minority"), func(ctx context.Context) error {
		executor, ok := r.executor.(interface {
			Diagnose(context.Context, core.NodeID, kv.Command) Outcome
		})
		if !ok {
			return scenarioFailure(errors.New("共享执行器不支持定向诊断"), msg("backend.reason.diagnosis-unavailable"))
		}
		before := c.State().Nodes[old]
		result := executor.Diagnose(ctx, old, kv.Command{Operation: kv.Put, Key: "demo-partition", Value: "少数派未确认写入", Version: 1})
		after := c.State().Nodes[old]
		if result.Result.Code != "WRITE_UNKNOWN" || after.LastLogIndex <= before.LastLogIndex || after.CommitIndex != before.CommitIndex || after.KV["demo-partition"].Version != 1 {
			return scenarioFailure(fmt.Errorf("少数派诊断不符合预期：code=%s commit=%d/%d", result.Result.Code, before.CommitIndex, after.CommitIndex), msg("backend.reason.diagnosis-mismatch", "code", string(result.Result.Code), "before", before.CommitIndex, "after", after.CommitIndex))
		}
		c.note(r, fmt.Sprintf("节点 %d 本地角色仍为 %s；提案已追加但未提交，结果未知", old, after.Role), msg("backend.event.minority", "node", int(old), "role", string(after.Role)))
		return nil
	}); err != nil {
		return err
	}
	if err := c.step(r, "多数派选举并继续提交新版本", msg("backend.step.majority-continues"), func(ctx context.Context) error {
		if _, err := c.findLeader(ctx, old); err != nil {
			return err
		}
		_, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-partition", Value: "多数派继续服务", Version: 1})
		return err
	}); err != nil {
		return err
	}
	if err := c.step(r, "恢复双向网络", msg("backend.step.restore-network"), func(ctx context.Context) error {
		return c.runControl(r, func(g *generation) error { return g.net.SetLinks(fullMesh()) })
	}); err != nil {
		return err
	}
	return c.step(r, "正式读取并核对提交与副本收敛", msg("backend.step.verify-convergence"), func(ctx context.Context) error {
		if err := c.finalRead(ctx, r, "demo-partition", "多数派继续服务", 2); err != nil {
			return err
		}
		c.note(r, "分区恢复：全部副本的提交/应用索引、值和版本一致；未提交冲突日志允许被覆盖", msg("backend.event.converged"))
		return nil
	})
}
func (c *Cluster) snapshotScenario(r *scenarioRun) error {
	var leader, lagger core.NodeID
	var version uint64
	var value string
	var boundary int
	if err := c.step(r, "等待 Leader 选举", msg("backend.step.wait-leader"), func(ctx context.Context) error {
		var err error
		leader, err = c.findLeader(ctx, -1)
		lagger = (leader + 1) % core.NodeCount
		return err
	}); err != nil {
		return err
	}
	if err := c.step(r, "停止一个 Follower 并保留其存储", msg("backend.step.stop-follower"), func(ctx context.Context) error { return c.stopForScenario(r, lagger) }); err != nil {
		return err
	}
	laggingIndex := c.State().Nodes[lagger].LastLogIndex
	ready := func() bool {
		for _, n := range c.State().Nodes {
			if n.Running && n.Role == core.Leader && n.SnapshotIndex > laggingIndex {
				boundary = n.SnapshotIndex
				return true
			}
		}
		return false
	}
	batches := 0
	for ; batches < 8 && !ready(); batches++ {
		batch := batches + 1
		if err := c.step(r, fmt.Sprintf("制造快照：第 %d 批（最多 24 次写入）", batch), msg("backend.step.snapshot-batch", "batch", batch), func(ctx context.Context) error {
			for range 24 {
				if ready() {
					break
				}
				value = strings.Repeat("s", 1000) + fmt.Sprintf("%024d", version+1)
				out, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-snapshot", Value: value, Version: version})
				if err != nil {
					return err
				}
				version = out.Result.Version
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if !ready() {
		return scenarioFailure(errors.New("8 批写入后仍未观察到 64 KiB 阈值触发的自动快照"), msg("backend.reason.snapshot-missing"))
	}
	c.mu.Lock()
	if c.run == r {
		c.scenario.TotalSteps = 5 + batches
	}
	c.mu.Unlock()
	c.note(r, fmt.Sprintf("真实日志已压缩至快照索引 %d，共 %d 批/%d 次写入", boundary, batches, version), msg("backend.event.compacted", "index", boundary, "batches", batches, "writes", fmt.Sprint(version)))
	if err := c.step(r, "恢复落后 Follower", msg("backend.step.restore-follower"), func(ctx context.Context) error { return c.startForScenario(r, lagger) }); err != nil {
		return err
	}
	if err := c.step(r, "等待真实 InstallSnapshot 与状态机安装", msg("backend.step.wait-snapshot"), func(ctx context.Context) error {
		return wait(ctx, func() bool {
			state := c.State()
			n := state.Nodes[lagger]
			v := n.KV["demo-snapshot"]
			return c.Stats().Nodes[lagger].RSM.SnapshotsInstalled > 0 && n.SnapshotIndex >= boundary && n.LastApplied >= boundary && v.Version == version && v.Value == value
		})
	}); err != nil {
		return err
	}
	return c.step(r, "快照后写入、正式读取并核对全部副本", msg("backend.step.verify-snapshot"), func(ctx context.Context) error {
		out, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-snapshot", Value: "快照后的新写入", Version: version})
		if err != nil {
			return err
		}
		if err := c.finalRead(ctx, r, "demo-snapshot", "快照后的新写入", out.Result.Version); err != nil {
			return err
		}
		c.note(r, fmt.Sprintf("节点 %d 已实际安装快照并应用后续日志；正式读取及全部副本版本 %d 一致", lagger, out.Result.Version), msg("backend.event.snapshot-verified", "node", int(lagger), "version", fmt.Sprint(out.Result.Version)))
		return nil
	})
}
