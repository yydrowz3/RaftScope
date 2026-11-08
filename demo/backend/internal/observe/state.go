package observe

import (
	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/kv"
)

func State(s cluster.State) api.ClusterState {
	result := api.ClusterState{ClusterID: s.ClusterID, Metrics: s.Metrics, Nodes: make([]api.NodeState, 0, len(s.Nodes)), RecentOperations: make([]api.RecentOperation, 0, len(s.RecentOperations)), Scenario: s.Scenario}
	if result.Scenario.Status == "" {
		result.Scenario.Status = api.ScenarioIdle
	}
	result.Network = api.NetworkState{Links: api.NetworkMatrix(s.Network.Links), Sent: s.Network.Stats.Sent, Succeeded: s.Network.Stats.Succeeded, Failed: s.Network.Stats.Failed}
	for _, n := range s.Nodes {
		dto := api.NodeState{ID: api.NodeID(n.ID), InstanceID: string(n.InstanceID), Running: n.Running, Role: api.Role(n.Role), Term: n.Term, FirstLogIndex: n.FirstLogIndex, LastLogIndex: n.LastLogIndex, CommitIndex: n.CommitIndex, LastApplied: n.LastApplied, SnapshotIndex: n.SnapshotIndex, SnapshotTerm: n.SnapshotTerm, StateBytes: n.StateBytes, SnapshotBytes: n.SnapshotBytes, Logs: make([]api.LogSummary, 0, len(n.Logs)), KV: make(map[string]api.KVValue, len(n.KV))}
		logs := n.Logs
		if len(logs) > 100 {
			logs = logs[len(logs)-100:]
		}
		for _, l := range logs {
			dto.Logs = append(dto.Logs, api.LogSummary{Index: l.Index, Term: l.Term, Internal: l.Internal, Summary: l.Summary})
		}
		for key, v := range n.KV {
			dto.KV[key] = api.KVValue{Value: v.Value, Version: v.Version}
		}
		result.Nodes = append(result.Nodes, dto)
	}
	for _, o := range s.RecentOperations {
		recent := api.RecentOperation{ClusterID: o.ClusterID, RequestID: o.RequestID, Time: o.Time, Operation: api.Operation(o.Command.Operation), Key: o.Command.Key, DurationMs: o.Duration.Milliseconds()}
		if o.Result.Code == kv.OK {
			recent.Result = &api.KVValue{Value: o.Result.Value, Version: o.Result.Version}
		} else {
			recent.Error = &api.Error{Code: api.ErrorCode(o.Result.Code), Message: Message(api.ErrorCode(o.Result.Code))}
		}
		result.RecentOperations = append(result.RecentOperations, recent)
	}
	return result
}
func Message(code api.ErrorCode) string {
	switch code {
	case api.ScenarioBusy:
		return "演示正在占用集群控制权"
	case api.NoKey:
		return "键不存在"
	case api.VersionConflict:
		return "版本冲突，请重新读取"
	case api.WriteUnknown:
		return "写入结果未知，请重新读取核对"
	case api.Timeout:
		return "请求超时"
	case api.CapacityExceeded:
		return "资源容量已达上限"
	case api.InvalidArgument:
		return "请求参数不合法"
	}
	return "请求未完成"
}
