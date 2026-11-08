// Package cluster owns one shared five-node generation and serial controls.
package cluster

import (
	"context"
	"crypto/rand"
	"errors"
	mathrand "math/rand"
	"sync"
	"sync/atomic"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/client"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/node"
	"kvserver-demo/internal/raft"
	"kvserver-demo/internal/rsm"
	"kvserver-demo/internal/storage"
	"kvserver-demo/internal/transport"
)

const RecentLimit = 20

var ErrClosed = errors.New("cluster is closed")

type Config struct {
	StepTimeout time.Duration                     // Tests may shorten the production 10-second step deadline.
	Seed        int64                             // Nonzero test seed. Production delegates randomness to Raft.
	WrapTarget  func(client.Target) client.Target // Optional synchronous, cancellable fault adapter.
}
type Outcome struct {
	ClusterID, RequestID string
	Time                 time.Time
	Command              kv.Command
	Result               kv.Result
	Duration             time.Duration
}
type State struct {
	ClusterID        string
	Metrics          api.KVMetrics
	Nodes            [core.NodeCount]core.NodeState
	Network          transport.Snapshot
	RecentOperations []Outcome
	Scenario         api.ScenarioState
	ScenarioEvents   []ScenarioEvent
}
type Stats struct {
	ActiveRequests int
	ScenarioTasks  int
	Nodes          [core.NodeCount]node.Stats
	Network        transport.Snapshot
}
type generation struct {
	mu       sync.RWMutex
	id       string
	ctx      context.Context
	cancel   context.CancelFunc
	net      *transport.Network
	nodes    [core.NodeCount]*node.Node
	stores   [core.NodeCount]*storage.Memory
	starts   [core.NodeCount]int64
	recent   []Outcome
	metrics  operationWindow
	client   *client.Client
	requests sync.WaitGroup
	active   atomic.Int32
	retiring bool // Protected by Cluster.mu, serializes admission with Wait.
}
type Cluster struct {
	lifecycle      sync.Mutex // Serializes scenario start/cancel/reset/close, never ordinary run steps.
	run            *scenarioRun
	scenario       api.ScenarioState
	scenarioEvents []ScenarioEvent
	control        sync.Mutex
	mu             sync.RWMutex
	current        *generation
	closed         bool
	cfg            Config
	lastRetired    Stats
}

func New(cfg Config) (*Cluster, error) {
	c := &Cluster{cfg: cfg, scenario: api.ScenarioState{Status: api.ScenarioIdle}}
	g, err := c.create()
	if err != nil {
		return nil, err
	}
	c.current = g
	return c, nil
}
func (c *Cluster) create() (*generation, error) {
	ctx, cancel := context.WithCancel(context.Background())
	g := &generation{id: rand.Text(), ctx: ctx, cancel: cancel, net: transport.New(), recent: make([]Outcome, 0, RecentLimit)}
	for id := range g.nodes {
		g.stores[id] = storage.New()
		n, err := c.newNode(g, id)
		if err != nil {
			cancel()
			for _, n := range g.nodes {
				if n != nil {
					n.Stop()
				}
			}
			g.net.Close()
			return nil, err
		}
		g.nodes[id] = n
	}
	var target client.Target = target{g: g}
	if c.cfg.WrapTarget != nil {
		target = c.cfg.WrapTarget(target)
	}
	g.client = client.New(target)
	return g, nil
}
func (c *Cluster) newNode(g *generation, id int) (*node.Node, error) {
	g.starts[id]++
	var random *mathrand.Rand
	if c.cfg.Seed != 0 {
		random = mathrand.New(mathrand.NewSource(c.cfg.Seed + int64(id)*1009 + (g.starts[id]-1)*100003))
	}
	return node.New(node.Config{ID: core.NodeID(id), Storage: g.stores[id], Network: g.net, Random: random})
}

type target struct{ g *generation }

func (t target) Call(ctx context.Context, id core.NodeID, command kv.Command) (kv.Result, error) {
	if id < 0 || int(id) >= core.NodeCount {
		return kv.Result{}, &transport.CallError{Delivery: transport.NotDelivered, Cause: transport.ErrInvalidNode}
	}
	if err := ctx.Err(); err != nil {
		return kv.Result{}, &transport.CallError{Delivery: transport.NotDelivered, Cause: err}
	}
	t.g.mu.RLock()
	n := t.g.nodes[id]
	t.g.mu.RUnlock()
	if n == nil || n.Stopped() {
		return kv.Result{}, &transport.CallError{Delivery: transport.NotDelivered, Cause: transport.ErrUnavailable}
	}
	result, err := n.Submit(ctx, command)
	if err != nil {
		return kv.Result{}, err
	}
	t.g.mu.RLock()
	current := t.g.nodes[id]
	t.g.mu.RUnlock()
	if current != n || n.Stopped() || t.g.ctx.Err() != nil {
		return kv.Result{}, &transport.CallError{Delivery: transport.OutcomeUnknown, Cause: transport.ErrUnavailable}
	}
	return result, nil
}
func (c *Cluster) Execute(ctx context.Context, command kv.Command) Outcome {
	return c.execute(ctx, command, nil)
}

// ExecuteAt is restricted to the current scenario capability and makes exactly
// one bounded submission to the selected node. It is not an HTTP read route.
func (c *Cluster) ExecuteAt(ctx context.Context, id core.NodeID, command kv.Command) Outcome {
	if owner, _ := ctx.Value(scenarioKey{}).(*scenarioRun); owner == nil {
		return Outcome{Result: kv.Result{Code: ScenarioBusy}}
	}
	return c.execute(ctx, command, &id)
}
func (c *Cluster) execute(ctx context.Context, command kv.Command, diagnostic *core.NodeID) Outcome {
	start := time.Now()
	outcome := Outcome{RequestID: rand.Text(), Time: start.UTC(), Command: command}
	c.mu.RLock()
	g := c.current
	if g != nil {
		outcome.ClusterID = g.id
	}
	if c.closed || g == nil || g.retiring {
		c.mu.RUnlock()
		outcome.Result = kv.Result{Code: client.Timeout}
		return outcome
	}
	if code := c.checkOperationLocked(ctx); code != kv.OK {
		c.mu.RUnlock()
		outcome.Result = kv.Result{Code: code}
		return outcome
	}
	if code := kv.Validate(command); code != kv.OK {
		c.mu.RUnlock()
		outcome.Result = kv.Result{Code: code}
		return outcome
	}
	g.requests.Add(1)
	g.active.Add(1)
	c.mu.RUnlock()
	defer func() { g.active.Add(-1); g.requests.Done() }()
	scoped, cancel := context.WithCancel(ctx)
	finished := make(chan struct{})
	stop := context.AfterFunc(g.ctx, func() { defer close(finished); cancel() })
	defer func() {
		if !stop() {
			<-finished
		}
		cancel()
	}()
	if g.ctx.Err() != nil {
		cancel()
	}
	if diagnostic == nil {
		outcome.Result = g.client.Do(scoped, command)
	} else {
		single, cancel := context.WithTimeout(scoped, client.AttemptTimeout)
		result, err := (target{g: g}).Call(single, *diagnostic, command)
		cancel()
		if err == nil {
			outcome.Result = result
		} else if command.Operation == kv.Put && rsm.MayHaveExecuted(err) {
			outcome.Result = kv.Result{Code: client.WriteUnknown}
		} else {
			outcome.Result = kv.Result{Code: client.Timeout}
		}
	}
	outcome.Duration = time.Since(start)
	c.mu.RLock()
	if c.current == g && !g.retiring && !c.closed {
		g.mu.Lock()
		g.metrics.record(outcome.Result.Code == kv.OK)
		if len(g.recent) == RecentLimit {
			copy(g.recent, g.recent[1:])
			g.recent[len(g.recent)-1] = outcome
		} else {
			g.recent = append(g.recent, outcome)
		}
		g.mu.Unlock()
	}
	c.mu.RUnlock()
	return outcome
}
func (c *Cluster) State() State {
	c.mu.RLock()
	g := c.current
	scenario := cloneScenario(c.scenario)
	c.mu.RUnlock()
	if g == nil {
		return State{}
	}
	g.mu.RLock()
	nodes := g.nodes
	recent := append([]Outcome{}, g.recent...)
	metrics := g.metrics.snapshot()
	g.mu.RUnlock()
	state := State{ClusterID: g.id, Metrics: metrics, Network: g.net.Snapshot(), RecentOperations: recent, Scenario: scenario}
	for id, n := range nodes {
		if n != nil {
			state.Nodes[id] = n.State()
		}
	}
	return state
}
func stats(g *generation) Stats {
	if g == nil {
		return Stats{}
	}
	g.mu.RLock()
	nodes := g.nodes
	g.mu.RUnlock()
	s := Stats{ActiveRequests: int(g.active.Load()), Network: g.net.Snapshot()}
	for id, n := range nodes {
		if n != nil {
			s.Nodes[id] = n.Stats()
		}
	}
	return s
}
func (c *Cluster) Stats() Stats {
	c.mu.RLock()
	g := c.current
	running := c.run != nil
	c.mu.RUnlock()
	s := stats(g)
	if running {
		s.ScenarioTasks = 1
	}
	return s
}
func (c *Cluster) LastRetired() Stats { c.mu.RLock(); defer c.mu.RUnlock(); return c.lastRetired }
func (c *Cluster) generation() (*generation, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, ErrClosed
	}
	if c.run != nil {
		return nil, ErrScenarioBusy
	}
	if c.current == nil || c.current.retiring {
		return nil, transport.ErrUnavailable
	}
	return c.current, nil
}
func (c *Cluster) StopNode(id core.NodeID) error {
	if id < 0 || int(id) >= core.NodeCount {
		return transport.ErrInvalidNode
	}
	c.control.Lock()
	defer c.control.Unlock()
	g, err := c.generation()
	if err != nil {
		return err
	}
	return c.stopNode(g, id)
}
func (c *Cluster) stopNode(g *generation, id core.NodeID) error {
	g.mu.RLock()
	n := g.nodes[id]
	g.mu.RUnlock()
	n.Stop()
	return nil
}
func (c *Cluster) StartNode(id core.NodeID) error {
	if id < 0 || int(id) >= core.NodeCount {
		return transport.ErrInvalidNode
	}
	c.control.Lock()
	defer c.control.Unlock()
	g, err := c.generation()
	if err != nil {
		return err
	}
	return c.startNode(g, id)
}
func (c *Cluster) startNode(g *generation, id core.NodeID) error {
	g.mu.RLock()
	old := g.nodes[id]
	g.mu.RUnlock()
	if !old.Stopped() {
		return nil
	}
	n, err := c.newNode(g, int(id))
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.nodes[id] = n
	g.mu.Unlock()
	return nil
}
func (c *Cluster) SetLinks(links transport.Matrix) error {
	c.control.Lock()
	defer c.control.Unlock()
	g, err := c.generation()
	if err != nil {
		return err
	}
	return g.net.SetLinks(links)
}
func (c *Cluster) retire(g *generation) {
	c.mu.Lock()
	g.retiring = true
	g.cancel()
	c.mu.Unlock()
	g.requests.Wait()
	for _, n := range g.nodes {
		n.Stop()
	}
	g.net.Close()
	c.mu.Lock()
	c.lastRetired = stats(g)
	c.mu.Unlock()
}
func (c *Cluster) Reset() (string, error) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.cancelScenario(context.Background())
	c.control.Lock()
	defer c.control.Unlock()
	return c.resetLocked()
}
func (c *Cluster) resetLocked() (string, error) {
	c.mu.RLock()
	g := c.current
	closed := c.closed
	c.mu.RUnlock()
	if closed {
		return "", ErrClosed
	}
	if g != nil {
		c.retire(g)
	}
	next, err := c.create()
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.current = next
	c.scenario = api.ScenarioState{Status: api.ScenarioIdle}
	c.scenarioEvents = nil
	c.mu.Unlock()
	return next.id, nil
}
func (c *Cluster) Close() {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.cancelScenario(context.Background())
	c.control.Lock()
	defer c.control.Unlock()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	g := c.current
	c.mu.Unlock()
	if g != nil {
		c.retire(g)
	}
}

// Observation captures one generation and drains its bounded, nonblocking Raft
// hints. The observer never proposes commands or calls back under algorithm locks.
func (c *Cluster) Observation() (State, []raft.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g := c.current
	if g == nil {
		return State{}, nil
	}
	g.mu.RLock()
	nodes := g.nodes
	recent := append([]Outcome{}, g.recent...)
	metrics := g.metrics.snapshot()
	g.mu.RUnlock()
	state := State{ClusterID: g.id, Metrics: metrics, Network: g.net.Snapshot(), RecentOperations: recent, Scenario: cloneScenario(c.scenario), ScenarioEvents: append([]ScenarioEvent{}, c.scenarioEvents...)}
	c.scenarioEvents = nil
	events := make([]raft.Event, 0)
	for id, n := range nodes {
		if n == nil {
			continue
		}
		state.Nodes[id] = n.State()
		for range 128 {
			select {
			case e := <-n.Events():
				events = append(events, e)
			default:
				goto drained
			}
		}
	drained:
	}
	return state, events
}
