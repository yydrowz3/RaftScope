import { useEffect } from "react";
import { Panel } from "@/components/console/panel";
import { useCluster } from "@/stores/cluster";
import type { NodeState } from "@/types/api";
function status(index: number, node: NodeState) {
  return index <= node.lastApplied ? "已应用" : index <= node.commitIndex ? "已提交" : "未提交";
}
function statusClass(index: number, node: NodeState) {
  return index <= node.lastApplied
    ? "applied"
    : index <= node.commitIndex
      ? "committed"
      : "pending";
}
export function LogPanel() {
  const nodes = useCluster((s) => s.state?.nodes);
  const selected = useCluster((s) => s.selectedLog);
  const select = useCluster((s) => s.selectLog);
  const displayed = nodes?.map((n) => ({ ...n, logs: n.logs.slice(-100) }));
  const indices = [
    ...new Set(
      displayed?.flatMap((n) => [
        ...n.logs.map((l) => l.index),
        ...(n.snapshotIndex > 0 ? [n.snapshotIndex] : []),
      ]) ?? [],
    ),
  ].sort((a, b) => a - b);
  const selectedNode = displayed?.find((n) => n.id === selected?.nodeId);
  const selectedEntry = selectedNode?.logs.find((l) => l.index === selected?.index);
  useEffect(() => {
    if (selected && !selectedEntry) select(null);
  }, [selected, selectedEntry, select]);
  const truncated = displayed?.some(
    (n) => n.logs.length >= 100 || (n.logs[0]?.index ?? n.firstLogIndex) > n.firstLogIndex,
  );
  return (
    <Panel
      id="logs"
      title="复制日志"
      eyebrow="03 / REPLICATED LOG"
      className="logs-panel"
      aside={
        <div className="log-legend">
          <span className="applied">已应用</span>
          <span className="committed">已提交</span>
          <span className="pending">未提交</span>
        </div>
      }
    >
      {displayed && indices.length ? (
        <div className="log-scroll" role="region" aria-label="日志表滚动区域" tabIndex={0}>
          <table className="logs-table">
            <caption className="sr-only">按全局索引对齐的节点日志</caption>
            <thead>
              <tr>
                <th scope="col">全局索引</th>
                {displayed.map((n) => (
                  <th scope="col" key={n.id}>
                    节点 {n.id}
                    <span>
                      {n.running ? "运行中" : "已停止"} · commit {n.commitIndex} / applied{" "}
                      {n.lastApplied}
                    </span>
                    <small>
                      快照 ≤ {n.snapshotIndex} / term {n.snapshotTerm}
                    </small>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {indices.map((index) => (
                <tr key={index}>
                  <th scope="row">#{index}</th>
                  {displayed.map((n) => {
                    const log = n.logs.find((l) => l.index === index);
                    return (
                      <td key={n.id}>
                        {log ? (
                          <button
                            className={`log-entry ${statusClass(index, n)}`}
                            aria-pressed={selected?.nodeId === n.id && selected.index === index}
                            aria-label={`节点 ${n.id} 日志 ${index} ${status(index, n)}`}
                            onClick={() => select({ nodeId: n.id, index })}
                          >
                            <span>
                              term {log.term}
                              <b>{status(index, n)}</b>
                            </span>
                            <strong>{log.internal ? "内部空操作" : "用户操作"}</strong>
                            <small>{log.summary}</small>
                          </button>
                        ) : index <= n.snapshotIndex ? (
                          <span className="snapshot-marker">
                            <span>
                              {index === n.snapshotIndex
                                ? `快照边界 ${n.snapshotIndex}`
                                : "快照覆盖"}
                            </span>
                            <small>无保留日志内容</small>
                          </span>
                        ) : index <= n.lastLogIndex &&
                          index < (n.logs[0]?.index ?? n.firstLogIndex) ? (
                          <span className="log-missing">展示已截断</span>
                        ) : (
                          <span
                            className="log-missing"
                            aria-label={`节点 ${n.id} 尚无日志 ${index}`}
                          >
                            —
                          </span>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="empty-state">{nodes ? "当前没有保留日志或快照边界" : "等待节点日志"}</div>
      )}
      {truncated && (
        <p className="truncation-note">
          每节点仅展示最近 100 条日志；更早日志展示已截断，压缩以快照边界为准。
        </p>
      )}
      {selected && selectedEntry && selectedNode && (
        <div className="log-detail" role="region" aria-label="已选日志">
          <strong>
            节点 {selected.nodeId} / 全局索引 {selected.index}
          </strong>
          <span>
            term {selectedEntry.term} · {status(selected.index, selectedNode)}
          </span>
          <p>
            {selectedEntry.internal ? "内部空操作，仅推进应用索引" : "用户请求日志"} ·{" "}
            {selectedEntry.summary}
          </p>
          <button className="text-link" onClick={() => select(null)}>
            清除日志选择
          </button>
        </div>
      )}
      <p className="permission-note">
        全局索引按行对齐。提交与应用状态来自节点实际索引；快照标记不代表仍保留对应日志内容。
      </p>
    </Panel>
  );
}
