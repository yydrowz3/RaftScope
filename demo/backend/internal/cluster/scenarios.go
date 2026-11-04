package cluster

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/transport"
)

var ErrScenarioBusy = errors.New("scenario owns cluster control")
var ErrInvalidScenario = errors.New("invalid scenario")

const ScenarioBusy kv.Code = "SCENARIO_BUSY"
const scenarioEventLimit = 128

type ScenarioExecutor interface {
	Execute(context.Context, kv.Command) Outcome
}
type ScenarioEvent struct {
	Type    api.EventType
	Summary string
	Message *api.LocalizedMessage
}
type scenarioKey struct{}
type scenarioRun struct {
	id       string
	g        *generation
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	executor ScenarioExecutor
	stopped  [core.NodeCount]bool
}

var ScenarioNames = map[api.ScenarioID]string{
	api.ElectionReplication: "选举与复制", api.LeaderFailover: "Leader 故障切换", api.NetworkPartition: "网络分区", api.SnapshotCatchup: "快照追赶",
}

func cloneScenario(s api.ScenarioState) api.ScenarioState {
	s.StepMessage = api.CloneMessage(s.StepMessage)
	s.ReasonMessage = api.CloneMessage(s.ReasonMessage)
	if s.RunID != nil {
		v := *s.RunID
		s.RunID = &v
	}
	if s.ID != nil {
		v := *s.ID
		s.ID = &v
	}
	if s.Reason != nil {
		v := *s.Reason
		s.Reason = &v
	}
	return s
}
func (c *Cluster) Scenario() api.ScenarioState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneScenario(c.scenario)
}
func (c *Cluster) CheckOperation(ctx context.Context) kv.Code {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.checkOperationLocked(ctx)
}
func (c *Cluster) checkOperationLocked(ctx context.Context) kv.Code {
	owner, _ := ctx.Value(scenarioKey{}).(*scenarioRun)
	if owner != nil && (owner != c.run || owner.g != c.current) {
		return kv.Code("TIMEOUT")
	}
	if c.run != nil && owner != c.run {
		return ScenarioBusy
	}
	return kv.OK
}
func (c *Cluster) scenarioEventLocked(kind api.EventType, summary string, message *api.LocalizedMessage) {
	if len(c.scenarioEvents) == scenarioEventLimit {
		copy(c.scenarioEvents, c.scenarioEvents[1:])
		c.scenarioEvents[len(c.scenarioEvents)-1] = ScenarioEvent{kind, summary, api.CloneMessage(message)}
	} else {
		c.scenarioEvents = append(c.scenarioEvents, ScenarioEvent{kind, summary, api.CloneMessage(message)})
	}
}
func (c *Cluster) StartScenario(id api.ScenarioID, executor ScenarioExecutor) (api.ScenarioState, error) {
	if (id != api.ElectionReplication && id != api.LeaderFailover && id != api.NetworkPartition && id != api.SnapshotCatchup) || executor == nil {
		return api.ScenarioState{}, ErrInvalidScenario
	}
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.control.Lock()
	defer c.control.Unlock()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return api.ScenarioState{}, ErrClosed
	}
	if c.run != nil {
		c.mu.Unlock()
		return api.ScenarioState{}, ErrScenarioBusy
	}
	r := &scenarioRun{id: rand.Text(), done: make(chan struct{}), executor: executor}
	r.ctx, r.cancel = context.WithCancel(context.WithValue(context.Background(), scenarioKey{}, r))
	c.run = r
	c.mu.Unlock()
	if _, err := c.resetLocked(); err != nil {
		r.cancel()
		c.mu.Lock()
		c.run = nil
		c.mu.Unlock()
		close(r.done)
		return api.ScenarioState{}, err
	}
	c.mu.Lock()
	r.g = c.current
	total := 3
	if id == api.LeaderFailover {
		total = 7
	}
	if id == api.NetworkPartition {
		total = 6
	}
	if id == api.SnapshotCatchup {
		total = 13
	}
	c.scenario = api.ScenarioState{RunID: &r.id, ID: &id, Name: ScenarioNames[id], Status: api.ScenarioRunning, Step: "准备新集群", StepMessage: msg("backend.step.prepare"), TotalSteps: total}
	c.scenarioEventLocked(api.EventScenarioStep, "演示开始："+ScenarioNames[id], msg("backend.event.scenario-started", "scenarioId", string(id)))
	initial := cloneScenario(c.scenario)
	c.mu.Unlock()
	go c.runScenario(r, id)
	return initial, nil
}
func (c *Cluster) CancelScenario(ctx context.Context) (api.ScenarioState, error) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	err := c.cancelScenario(ctx)
	return c.Scenario(), err
}
func (c *Cluster) cancelScenario(ctx context.Context) error {
	c.mu.Lock()
	r := c.run
	if r != nil {
		c.scenario.Status = api.ScenarioCancelling
		c.scenario.Step = "正在恢复网络和节点"
		c.scenario.StepMessage = msg("backend.step.recover")
		r.cancel()
	}
	c.mu.Unlock()
	if r == nil {
		return nil
	}
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (c *Cluster) step(r *scenarioRun, name string, message *api.LocalizedMessage, fn func(context.Context) error) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	if c.run != r || c.current != r.g {
		c.mu.Unlock()
		return context.Canceled
	}
	c.scenario.StepIndex++
	c.scenario.Step = name
	c.scenario.StepMessage = api.CloneMessage(message)
	c.scenario.Progress = float64(c.scenario.StepIndex-1) / float64(c.scenario.TotalSteps)
	c.scenarioEventLocked(api.EventScenarioStep, name, message)
	c.mu.Unlock()
	timeout := 10 * time.Second
	if c.cfg.StepTimeout > 0 && c.cfg.StepTimeout < timeout {
		timeout = c.cfg.StepTimeout
	}
	ctx, cancel := context.WithTimeout(r.ctx, timeout)
	defer cancel()
	err := fn(ctx)
	if err == nil {
		err = ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		params := map[string]any{"stepKey": message.Key}
		for key, value := range message.Params {
			params[key] = value
		}
		return scenarioFailure(fmt.Errorf("步骤超时：%s", name), &api.LocalizedMessage{Key: "backend.reason.step-timeout", Params: params})
	}
	return err
}
func wait(ctx context.Context, condition func() bool) error {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if condition() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
func (c *Cluster) runControl(r *scenarioRun, fn func(*generation) error) error {
	c.control.Lock()
	defer c.control.Unlock()
	c.mu.RLock()
	valid := c.run == r && c.current == r.g && !c.closed
	c.mu.RUnlock()
	if !valid {
		return context.Canceled
	}
	return fn(r.g)
}
func (c *Cluster) stopForScenario(r *scenarioRun, id core.NodeID) error {
	return c.runControl(r, func(g *generation) error {
		if err := c.stopNode(g, id); err != nil {
			return err
		}
		r.stopped[id] = true
		return nil
	})
}
func (c *Cluster) startForScenario(r *scenarioRun, id core.NodeID) error {
	return c.runControl(r, func(g *generation) error {
		if err := c.startNode(g, id); err != nil {
			return err
		}
		r.stopped[id] = false
		return nil
	})
}
func (c *Cluster) cleanupScenario(r *scenarioRun) error {
	return c.runControl(r, func(g *generation) error {
		if err := g.net.SetLinks(fullMesh()); err != nil {
			return err
		}
		for id, stopped := range r.stopped {
			if stopped {
				if err := c.startNode(g, core.NodeID(id)); err != nil {
					return err
				}
				r.stopped[id] = false
			}
		}
		return nil
	})
}
func (c *Cluster) runScenario(r *scenarioRun, id api.ScenarioID) {
	var err error
	switch id {
	case api.ElectionReplication:
		err = c.electionScenario(r)
	case api.LeaderFailover:
		err = c.failoverScenario(r)
	case api.NetworkPartition:
		err = c.partitionScenario(r)
	case api.SnapshotCatchup:
		err = c.snapshotScenario(r)
	}
	cleanup := c.cleanupScenario(r)
	c.mu.Lock()
	if c.run == r && c.current == r.g {
		status := api.ScenarioCompleted
		reason := ""
		var reasonMessage *api.LocalizedMessage
		if r.ctx.Err() != nil {
			status = api.ScenarioCancelled
			reason = "演示已取消，网络与节点已恢复"
			reasonMessage = msg("backend.reason.cancelled")
		} else if err != nil {
			status = api.ScenarioFailed
			reason = err.Error()
			reasonMessage = failureMessage(err)
		}
		if cleanup != nil {
			status = api.ScenarioFailed
			reason = "恢复失败：" + cleanup.Error()
			reasonMessage = msg("backend.reason.recovery-failed")
		}
		c.scenario.Status = status
		c.scenario.Step = "清理完成"
		c.scenario.StepMessage = msg("backend.step.cleaned")
		c.scenario.ReasonMessage = api.CloneMessage(reasonMessage)
		if status == api.ScenarioCompleted {
			c.scenario.Progress = 1
			c.scenario.Step = "演示完成"
			c.scenario.StepMessage = msg("backend.step.completed")
		}
		if reason != "" {
			c.scenario.Reason = &reason
		}
		c.scenarioEventLocked(api.EventScenarioFinished, fmt.Sprintf("%s：%s", c.scenario.Name, status), msg("backend.event.scenario-finished", "scenarioId", string(id), "status", string(status)))
		c.run = nil
	}
	c.mu.Unlock()
	r.cancel()
	close(r.done)
}
func (c *Cluster) findLeader(ctx context.Context, exclude core.NodeID) (core.NodeID, error) {
	var id core.NodeID
	err := wait(ctx, func() bool {
		for _, n := range c.State().Nodes {
			if n.ID != exclude && n.Running && n.Role == core.Leader {
				id = n.ID
				return true
			}
		}
		return false
	})
	return id, err
}
func (c *Cluster) scenarioKV(ctx context.Context, r *scenarioRun, command kv.Command) (Outcome, error) {
	for {
		result := r.executor.Execute(ctx, command)
		if result.Result.Code == kv.OK {
			return result, nil
		}
		if result.Result.Code != kv.Code("RATE_LIMITED") {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			return result, scenarioFailure(fmt.Errorf("KV 请求未完成：%s", result.Result.Code), msg("backend.reason.kv-failed", "code", string(result.Result.Code)))
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result, ctx.Err()
		case <-timer.C:
		}
	}
}
func (c *Cluster) replicas(ctx context.Context, r *scenarioRun, key, value string, version uint64) error {
	return wait(ctx, func() bool {
		state := c.State()
		if state.ClusterID != r.g.id {
			return false
		}
		for _, n := range state.Nodes {
			v, ok := n.KV[key]
			if !n.Running || !ok || v.Value != value || v.Version != version {
				return false
			}
		}
		return true
	})
}
func (c *Cluster) electionScenario(r *scenarioRun) error {
	if err := c.step(r, "等待真实 Leader 选举", msg("backend.step.elect-leader"), func(ctx context.Context) error { _, err := c.findLeader(ctx, -1); return err }); err != nil {
		return err
	}
	if err := c.step(r, "提交条件写入并等待多数派应用", msg("backend.step.commit-write"), func(ctx context.Context) error {
		_, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-election", Value: "Raft 达成共识", Version: 0})
		return err
	}); err != nil {
		return err
	}
	return c.step(r, "核对全部副本的值与版本", msg("backend.step.verify-replicas"), func(ctx context.Context) error { return c.replicas(ctx, r, "demo-election", "Raft 达成共识", 1) })
}
func (c *Cluster) failoverScenario(r *scenarioRun) error {
	var old core.NodeID
	if err := c.step(r, "选举 Leader 并提交初始值", msg("backend.step.elect-and-write"), func(ctx context.Context) error {
		var err error
		old, err = c.findLeader(ctx, -1)
		if err != nil {
			return err
		}
		_, err = c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-failover", Value: "故障前", Version: 0})
		return err
	}); err != nil {
		return err
	}
	if err := c.step(r, "停止当前 Leader", msg("backend.step.stop-leader"), func(ctx context.Context) error { return c.stopForScenario(r, old) }); err != nil {
		return err
	}
	if err := c.step(r, "等待其余节点选出新 Leader", msg("backend.step.elect-new-leader"), func(ctx context.Context) error { _, err := c.findLeader(ctx, old); return err }); err != nil {
		return err
	}
	if err := c.step(r, "由新多数派提交新版本", msg("backend.step.majority-write"), func(ctx context.Context) error {
		_, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Put, Key: "demo-failover", Value: "故障后", Version: 1})
		return err
	}); err != nil {
		return err
	}
	if err := c.step(r, "恢复原 Leader 节点", msg("backend.step.restore-leader"), func(ctx context.Context) error { return c.startForScenario(r, old) }); err != nil {
		return err
	}
	if err := c.step(r, "等待全部副本应用新版本", msg("backend.step.wait-replicas"), func(ctx context.Context) error { return c.replicas(ctx, r, "demo-failover", "故障后", 2) }); err != nil {
		return err
	}
	return c.step(r, "正式读取确认故障切换结果", msg("backend.step.verify-failover"), func(ctx context.Context) error {
		out, err := c.scenarioKV(ctx, r, kv.Command{Operation: kv.Get, Key: "demo-failover"})
		if err == nil && (out.Result.Version != 2 || out.Result.Value != "故障后") {
			return scenarioFailure(errors.New("最终读取与预期不一致"), msg("backend.reason.read-mismatch"))
		}
		return err
	})
}

func fullMesh() transport.Matrix {
	var links transport.Matrix
	for i := range links {
		for j := range links[i] {
			links[i][j] = true
		}
	}
	return links
}
