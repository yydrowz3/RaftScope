import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Dialog } from "@base-ui/react/dialog";
import { Play, Square, RotateCcw, Unplug } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Panel } from "@/components/console/panel";
import { errorMessage } from "@/api/http";
import { useCluster } from "@/stores/cluster";
import { useAccess } from "@/features/auth/access";
import { controlCluster, type Control } from "./controls";
import type { NetworkMatrix, NodeId, NodeState, Role } from "@/types/api";
const roles: Record<Role, string> = {
  leader: "Leader",
  follower: "Follower",
  candidate: "Candidate",
};
const pairs: [NodeId, NodeId][] = [
  [0, 1],
  [1, 2],
  [0, 2],
];
const points = [
  [90, 85],
  [310, 85],
  [200, 230],
];
function Topology({
  nodes,
  links,
  stale,
}: {
  nodes: NodeState[];
  links: NetworkMatrix;
  stale: boolean;
}) {
  return (
    <div className={`topology ${stale ? "stale-topology" : ""}`}>
      <svg viewBox="0 0 400 300" role="img" aria-labelledby="topology-title">
        <title id="topology-title">三节点双向网络拓扑{stale ? "（数据已过期）" : ""}</title>
        <defs>
          <marker
            id="link-arrow"
            viewBox="0 0 8 8"
            refX="6"
            refY="4"
            markerWidth="5"
            markerHeight="5"
            orient="auto-start-reverse"
          >
            <path d="M0 0L8 4L0 8" fill="none" stroke="currentColor" />
          </marker>
        </defs>
        {pairs.map(([a, b]) => {
          const [x1, y1] = points[a],
            [x2, y2] = points[b];
          const connected = links[a][b];
          return (
            <g key={`${a}-${b}`} className={connected ? "network-link" : "network-link broken"}>
              <line
                x1={x1}
                y1={y1}
                x2={x2}
                y2={y2}
                markerStart="url(#link-arrow)"
                markerEnd="url(#link-arrow)"
              />
              <text x={(x1 + x2) / 2 + (a === 0 && b === 2 ? -20 : 20)} y={(y1 + y2) / 2 - 10}>
                {connected ? `${a} ↔ ${b}` : "已断开"}
              </text>
            </g>
          );
        })}
        {nodes.map((n) => (
          <g
            key={n.id}
            className={`svg-node ${n.role} ${n.running ? "" : "stopped"}`}
            transform={`translate(${points[n.id][0]},${points[n.id][1]})`}
          >
            <circle r="30" />
            <text textAnchor="middle" y="6" className="node-number">
              {String(n.id).padStart(2, "0")}
            </text>
            <text textAnchor="middle" y="49" className="node-label">
              {n.running ? roles[n.role] : "已停止"}
            </text>
          </g>
        ))}
      </svg>
      <div className="topology-legend">
        <span>
          <i className="legend-dot leader" />
          Leader
        </span>
        <span>
          <i className="legend-dot candidate" />
          Candidate
        </span>
        <span>
          <i className="legend-dot follower" />
          Follower
        </span>
        <span>虚线 / 链路断开</span>
      </div>
    </div>
  );
}
export function ClusterPanel() {
  const state = useCluster((s) => s.state);
  const access = useAccess();
  const [confirm, setConfirm] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const mutation = useMutation({
    mutationFn: async (action: Control) => {
      if (!access.authenticated || !access.live || (access.busy && action.kind !== "reset"))
        throw new Error("当前身份或集群状态不允许操作");
      controller.current?.abort();
      const current = new AbortController();
      controller.current = current;
      const deadline = setTimeout(() => current.abort(), 5000);
      try {
        await controlCluster(action, current.signal);
      } finally {
        clearTimeout(deadline);
      }
    },
    onSuccess: () => setConfirm(false),
  });
  function toggle(a: NodeId, b: NodeId) {
    if (!state || !access.canOperate) return;
    const links = state.network.links.map((row) => [...row]) as NetworkMatrix;
    links[a][b] = links[b][a] = !links[a][b];
    mutation.mutate({ kind: "network", links });
  }
  return (
    <Panel
      id="cluster"
      title="集群拓扑"
      eyebrow="01 / CLUSTER"
      aside={
        <span className="badge">
          {state?.nodes.filter((n) => n.running).length ?? "—"} / 3 在线
        </span>
      }
    >
      {state ? (
        <>
          <Topology nodes={state.nodes} links={state.network.links} stale={!access.live} />
          <div className="node-grid">
            {state.nodes.map((n) => (
              <article
                className={`node-card ${n.role} ${n.running ? "" : "stopped"}`}
                key={n.id}
                aria-label={`节点 ${n.id}`}
              >
                <div className="node-card-heading">
                  <h3>节点 {n.id}</h3>
                  <span className={`role-label ${n.role}`}>
                    {n.running ? roles[n.role] : `已停止 · 上次 ${roles[n.role]}`}
                  </span>
                </div>
                <dl>
                  <div>
                    <dt>Term</dt>
                    <dd>{n.term}</dd>
                  </div>
                  <div>
                    <dt>已提交</dt>
                    <dd>{n.commitIndex}</dd>
                  </div>
                  <div>
                    <dt>已应用</dt>
                    <dd>{n.lastApplied}</dd>
                  </div>
                  <div>
                    <dt>快照 / term</dt>
                    <dd>
                      {n.snapshotIndex} / {n.snapshotTerm}
                    </dd>
                  </div>
                  <div>
                    <dt>状态字节</dt>
                    <dd>{n.stateBytes.toLocaleString()}</dd>
                  </div>
                  <div>
                    <dt>快照字节</dt>
                    <dd>{n.snapshotBytes.toLocaleString()}</dd>
                  </div>
                </dl>
                <Button
                  variant="outline"
                  size="sm"
                  className="node-control"
                  aria-label={`${n.running ? "停止" : "启动"}节点 ${n.id}`}
                  disabled={!access.canOperate || mutation.isPending}
                  onClick={() => mutation.mutate({ kind: n.running ? "stop" : "start", id: n.id })}
                >
                  {n.running ? <Square /> : <Play />}
                  {n.running ? "停止节点" : "启动节点"}
                </Button>
              </article>
            ))}
          </div>
          <div className="link-controls" aria-label="链路控制">
            {pairs.map(([a, b]) => (
              <Button
                key={`${a}-${b}`}
                size="sm"
                variant="outline"
                aria-pressed={!state.network.links[a][b]}
                disabled={!access.canOperate || mutation.isPending}
                onClick={() => toggle(a, b)}
              >
                <Unplug />
                {state.network.links[a][b] ? "断开" : "恢复"}链路 {a} ↔ {b}
              </Button>
            ))}
          </div>
        </>
      ) : (
        <div className="empty-state">等待实时集群状态</div>
      )}
      <div className="panel-actions">
        <Button
          variant="outline"
          disabled={!access.canOperate || !state || mutation.isPending}
          onClick={() =>
            mutation.mutate({
              kind: "network",
              links: [
                [true, true, true],
                [true, true, true],
                [true, true, true],
              ],
            })
          }
        >
          恢复全部连通
        </Button>
        <Dialog.Root
          open={confirm}
          onOpenChange={(value) => {
            if (!mutation.isPending) {
              mutation.reset();
              setConfirm(value);
            }
          }}
        >
          <Dialog.Trigger
            render={<Button variant="outline" disabled={!access.canReset || mutation.isPending} />}
          >
            <RotateCcw />
            重置集群
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Backdrop className="dialog-backdrop" />
            <Dialog.Popup className="dialog-popup">
              <div className="dialog-heading">
                <Dialog.Title>重置共享集群？</Dialog.Title>
              </div>
              <Dialog.Description>
                此操作将清空 KV、日志和事件，所有访客都会看到新的集群。当前管理员会话保留。
              </Dialog.Description>
              {mutation.error && (
                <p role="alert" className="error-message">
                  {errorMessage(mutation.error)}
                </p>
              )}
              <div className="panel-actions">
                <Dialog.Close render={<Button variant="outline" disabled={mutation.isPending} />}>
                  取消
                </Dialog.Close>
                <Button
                  variant="destructive"
                  disabled={!access.canReset || mutation.isPending}
                  onClick={() => mutation.mutate({ kind: "reset" })}
                >
                  {mutation.isPending ? "正在重置…" : "确认清空并重置"}
                </Button>
              </div>
            </Dialog.Popup>
          </Dialog.Portal>
        </Dialog.Root>
      </div>
      <p className="permission-note">
        {access.reason} 节点角色是本地认知，分区时可能出现多个 Leader。
      </p>
      {mutation.isPending && (
        <p role="status" className="control-status">
          正在操作，等待服务端状态确认…
        </p>
      )}
      {mutation.isSuccess && (
        <p role="status" className="control-status">
          操作已由服务端状态确认
        </p>
      )}
      {mutation.error && !confirm && (
        <p role="alert" className="error-message">
          {errorMessage(mutation.error)}
        </p>
      )}
    </Panel>
  );
}
