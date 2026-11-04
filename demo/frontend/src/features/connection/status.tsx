import { useCluster } from "@/stores/cluster";

export function ConnectionStatus() {
  const connection = useCluster((s) => s.connection);
  const hasState = useCluster((s) => s.state !== null);
  const label =
    connection === "live" ? "实时连接" : hasState ? "连接中断 · 数据已过期" : "正在连接集群…";
  return (
    <div role="status" className={`connection-chip ${connection !== "live" ? "is-stale" : ""}`}>
      <span className={`dot ${connection === "live" ? "" : "neutral"}`} />
      {label}
    </div>
  );
}
export function ClusterSummary() {
  const state = useCluster((s) => s.state);
  if (!state)
    return (
      <div className="summary-strip">
        <p className="muted">等待服务端首次状态，页面不会生成模拟集群数据。</p>
      </div>
    );
  return (
    <div className="summary-strip" aria-label="集群概览">
      <div>
        <span>运行节点</span>
        <strong>
          {state.nodes.filter((n) => n.running).length}
          <small> / 3</small>
        </strong>
      </div>
      <div>
        <span>本地 Leader</span>
        <strong>
          {state.nodes.filter((n) => n.running && n.role === "leader").length}
          <small> 个</small>
        </strong>
      </div>
      <div>
        <span>最高任期</span>
        <strong>{Math.max(...state.nodes.map((n) => n.term))}</strong>
      </div>
      <div>
        <span>RPC 成功 / 发送</span>
        <strong>
          {state.network.succeeded}
          <small> / {state.network.sent}</small>
        </strong>
      </div>
      <div className="cluster-id">
        <span>集群 ID</span>
        <code title={state.clusterId}>{state.clusterId}</code>
      </div>
    </div>
  );
}
export function ResetNotice() {
  const visible = useCluster((s) => s.resetNotice);
  const dismiss = useCluster((s) => s.dismissReset);
  return visible ? (
    <div className="notice" role="status">
      集群已更换，旧事件、请求展示与日志选择已清理。
      <button className="text-link" onClick={dismiss}>
        知道了
      </button>
    </div>
  ) : null;
}
