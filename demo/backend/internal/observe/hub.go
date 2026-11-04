// Package observe copies cluster state into bounded SSE broadcasts. No network
// writer or subscriber executes on a Raft lock or on its event delivery path.
package observe

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/raft"
)

const MaxConnections = 20
const HistoryLimit = 500
const QueueLimit = 8

type Source interface {
	Observation() (cluster.State, []raft.Event)
}
type Subscription struct {
	C       <-chan []byte
	hub     *Hub
	queue   chan []byte
	stopped bool
}

func (s *Subscription) Close() { s.hub.mu.Lock(); defer s.hub.mu.Unlock(); s.hub.release(s) }

type Hub struct {
	source   Source
	mu       sync.Mutex // Serializes collection, history and publication; never algorithm locks.
	state    api.ClusterState
	history  []api.Event
	sequence uint64
	subs     map[*Subscription]struct{}
	closed   bool
	cancel   context.CancelFunc
	done     chan struct{}
}

func New(source Source) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hub{source: source, subs: make(map[*Subscription]struct{}), cancel: cancel, done: make(chan struct{})}
	h.Refresh()
	go func() {
		defer close(h.done)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.Refresh()
			}
		}
	}()
	return h
}
func frame(name api.SSEName, value any) []byte {
	data, _ := json.Marshal(value)
	return []byte(fmt.Sprintf("event: %s\ndata: %s\nretry: 1000\n\n", name, data))
}
func eventFrame(e api.Event) []byte {
	data, _ := json.Marshal(e)
	return []byte(fmt.Sprintf("event: event\nid: %s:%d\ndata: %s\n\n", e.ClusterID, e.Sequence, data))
}
func (h *Hub) add(events *[]api.Event, id *api.NodeID, kind api.EventType, summary string, message *api.LocalizedMessage) {
	h.sequence++
	e := api.Event{ClusterID: h.state.ClusterID, Sequence: h.sequence, Time: time.Now().UTC(), NodeID: id, Type: kind, Summary: summary, Message: api.CloneMessage(message)}
	if len(h.history) == HistoryLimit {
		copy(h.history, h.history[1:])
		h.history[len(h.history)-1] = e
	} else {
		h.history = append(h.history, e)
	}
	*events = append(*events, e)
}
func (h *Hub) refresh() {
	if h.closed {
		return
	}
	raw, hints := h.source.Observation()
	next := State(raw)
	previous := h.state
	reset := previous.ClusterID != "" && previous.ClusterID != next.ClusterID
	h.state = next
	if reset {
		h.history = nil
		h.sequence = 0
	}
	events := make([]api.Event, 0)
	if reset {
		h.add(&events, nil, api.EventClusterReset, "集群已重置", &api.LocalizedMessage{Key: "backend.event.cluster-reset"})
	}
	for i, n := range next.Nodes {
		id := n.ID
		if previous.ClusterID != next.ClusterID || i >= len(previous.Nodes) || previous.Nodes[i].InstanceID != n.InstanceID || previous.Nodes[i].Running != n.Running {
			kind := api.EventNodeStarted
			summary := fmt.Sprintf("节点 %d 已启动", id)
			if !n.Running {
				kind = api.EventNodeStopped
				summary = fmt.Sprintf("节点 %d 已停止", id)
			}
			h.add(&events, &id, kind, summary, &api.LocalizedMessage{Key: "backend.event." + string(kind), Params: map[string]any{"node": int(id)}})
		}
	}
	kinds := map[raft.EventKind]api.EventType{raft.RoleChanged: api.EventRoleChanged, raft.LogAppended: api.EventLogAppended, raft.Committed: api.EventCommitted, raft.Applied: api.EventApplied, raft.SnapshotCreated: api.EventSnapshotCreated, raft.SnapshotInstalled: api.EventSnapshotInstalled}
	for _, e := range hints {
		kind, ok := kinds[e.Kind]
		if !ok {
			continue
		}
		id := api.NodeID(e.NodeID)
		h.add(&events, &id, kind, fmt.Sprintf("节点 %d %s，任期 %d，索引 %d", id, kind, e.Term, e.Index), &api.LocalizedMessage{Key: "backend.event.raft", Params: map[string]any{"node": int(id), "eventType": string(kind), "term": e.Term, "index": e.Index}})
	}
	if previous.ClusterID == next.ClusterID && previous.Network.Links != next.Network.Links {
		h.add(&events, nil, api.EventNetworkChanged, "网络连通矩阵已更新", &api.LocalizedMessage{Key: "backend.event.network-changed"})
	}
	seen := make(map[string]bool, len(previous.RecentOperations))
	if !reset {
		for _, o := range previous.RecentOperations {
			seen[o.RequestID] = true
		}
	}
	for _, o := range next.RecentOperations {
		if !seen[o.RequestID] {
			h.add(&events, nil, api.EventOperationFinished, "管理员 KV 请求已完成", &api.LocalizedMessage{Key: "backend.event.operation-finished"})
		}
	}
	for _, event := range raw.ScenarioEvents {
		h.add(&events, nil, event.Type, event.Summary, event.Message)
	}
	name := api.SSEState
	if reset {
		name = api.SSEReset
	}
	packet := frame(name, next)
	for _, e := range events {
		packet = append(packet, eventFrame(e)...)
	}
	for sub := range h.subs {
		if sub.stopped {
			continue
		}
		if reset { // Discard queued old-generation frames before the replacement.
			drainQueue(sub.queue)
			sub.queue <- packet
			h.stop(sub)
			continue
		}
		select {
		case sub.queue <- packet:
		default:
			drainQueue(sub.queue)
			h.stop(sub)
		}
	}
}
func (h *Hub) Refresh() { h.mu.Lock(); defer h.mu.Unlock(); h.refresh() }
func (h *Hub) State() api.ClusterState {
	h.mu.Lock()
	defer h.mu.Unlock()
	data, _ := json.Marshal(h.state)
	var result api.ClusterState
	_ = json.Unmarshal(data, &result)
	return result
}
func (h *Hub) Subscribe() (*Subscription, api.ErrorCode) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, api.Timeout
	}
	if len(h.subs) >= MaxConnections {
		return nil, api.RateLimited
	}
	q := make(chan []byte, QueueLimit)
	sub := &Subscription{C: q, queue: q, hub: h}
	packet := frame(api.SSEState, h.state)
	for _, e := range h.history {
		packet = append(packet, eventFrame(e)...)
	}
	q <- packet
	h.subs[sub] = struct{}{}
	return sub, ""
}
func (h *Hub) stop(sub *Subscription) {
	if !sub.stopped {
		sub.stopped = true
		close(sub.queue)
	}
}
func (h *Hub) release(sub *Subscription) {
	if _, ok := h.subs[sub]; ok {
		h.stop(sub)
		delete(h.subs, sub)
	}
}
func (h *Hub) Counts() (connections, events int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs), len(h.history)
}
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	h.cancel()
	for s := range h.subs {
		h.release(s)
	}
	h.mu.Unlock()
	<-h.done
}

func (h *Hub) ClusterID() string { h.mu.Lock(); defer h.mu.Unlock(); return h.state.ClusterID }

// Caller holds Hub.mu and the queue is still open.
func drainQueue(queue chan []byte) {
	for {
		select {
		case <-queue:
		default:
			return
		}
	}
}
