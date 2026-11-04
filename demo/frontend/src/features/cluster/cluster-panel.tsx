import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogClose,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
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
const nodeStyles: Record<Role, string> = {
  leader:
    "[&_circle]:fill-emerald-100 [&_circle]:stroke-emerald-600 dark:[&_circle]:fill-emerald-950 dark:[&_circle]:stroke-emerald-300",
  candidate:
    "[&_circle]:fill-violet-100 [&_circle]:stroke-violet-600 dark:[&_circle]:fill-violet-950 dark:[&_circle]:stroke-violet-300",
  follower: "[&_circle]:fill-muted [&_circle]:stroke-muted-foreground",
};
function nodePairs(nodes: NodeState[]): [NodeId, NodeId][] {
  return nodes.flatMap((node, i) =>
    nodes.slice(i + 1).map((other): [NodeId, NodeId] => [node.id, other.id]),
  );
}
function Topology({
  nodes,
  links,
  stale,
}: {
  nodes: NodeState[];
  links: NetworkMatrix;
  stale: boolean;
}) {
  const pairs = nodePairs(nodes);
  const points = nodes.map((_, i) => {
    const angle = (2 * Math.PI * i) / nodes.length - Math.PI / 2;
    return [220 + 120 * Math.cos(angle), 170 + 120 * Math.sin(angle)];
  });
  return (
    <div
      className={cn(
        "mb-5 rounded-lg border bg-muted/30 [background-image:radial-gradient(var(--border)_1px,transparent_1px)] [background-size:18px_18px]",
        stale && "opacity-65",
      )}
    >
      <svg
        className="block max-h-[360px] w-full"
        viewBox="0 0 440 380"
        role="img"
        aria-labelledby="topology-title"
      >
        <title id="topology-title">
          {nodes.length} 节点双向网络拓扑{stale ? "（数据已过期）" : ""}
        </title>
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
            <g
              key={`${a}-${b}`}
              className={cn(
                "[&_line]:stroke-current [&_line]:stroke-[1.5] [&_text]:fill-current [&_text]:font-mono [&_text]:text-[9px]",
                connected
                  ? "text-emerald-700 dark:text-emerald-400"
                  : "text-amber-700 dark:text-amber-400 [&_line]:[stroke-dasharray:5_5]",
              )}
            >
              <line
                x1={x1}
                y1={y1}
                x2={x2}
                y2={y2}
                markerStart="url(#link-arrow)"
                markerEnd="url(#link-arrow)"
              />
              <title>{`链路 ${a} ↔ ${b}：${connected ? "已连通" : "已断开"}`}</title>
            </g>
          );
        })}
        {nodes.map((n) => (
          <g
            key={n.id}
            className={cn(
              "[&_circle]:stroke-[1.5]",
              nodeStyles[n.role],
              !n.running && "opacity-55",
            )}
            transform={`translate(${points[n.id][0]},${points[n.id][1]})`}
          >
            <circle r="30" />
            <text textAnchor="middle" y="6" className="fill-foreground font-mono text-[21px]">
              {String(n.id).padStart(2, "0")}
            </text>
            <text textAnchor="middle" y="49" className="fill-muted-foreground text-[18px]">
              {n.running ? roles[n.role] : "已停止"}
            </text>
          </g>
        ))}
      </svg>
      <div className="flex flex-wrap justify-center gap-3 px-3 pb-4 text-[10px] text-muted-foreground">
        <span>
          <i className="mr-1.5 inline-block size-1.5 rounded-full bg-primary" />
          Leader
        </span>
        <span>
          <i className="mr-1.5 inline-block size-1.5 rounded-full bg-violet-600 dark:bg-violet-300" />
          Candidate
        </span>
        <span>
          <i className="mr-1.5 inline-block size-1.5 rounded-full bg-muted-foreground" />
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
        <Badge variant="outline" className="gap-1.5 font-mono text-[10px]">
          {state?.nodes.filter((n) => n.running).length ?? "—"} / {state?.nodes.length ?? "—"} 在线
        </Badge>
      }
    >
      {state ? (
        <>
          <Topology nodes={state.nodes} links={state.network.links} stale={!access.live} />
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {state.nodes.map((n) => (
              <article
                className={cn(
                  "min-w-0 rounded-lg border border-t-2 p-3 [&_dl]:my-3 [&_dl]:grid [&_dl]:gap-2 [&_dl]:text-[10px] [&_dl>div]:flex [&_dl>div]:justify-between [&_dl>div]:gap-1 [&_dt]:text-muted-foreground [&_dd]:font-mono",
                  n.role === "leader"
                    ? "border-t-primary"
                    : n.role === "candidate"
                      ? "border-t-violet-500"
                      : "border-t-border",
                  !n.running && "opacity-55",
                )}
                key={n.id}
                aria-label={`节点 ${n.id}`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <h3>节点 {n.id}</h3>
                  <span
                    className={cn(
                      "font-mono text-[9px]",
                      n.role === "leader"
                        ? "text-primary"
                        : n.role === "candidate"
                          ? "text-violet-700 dark:text-violet-300"
                          : "text-muted-foreground",
                    )}
                  >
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
                  className="w-full text-xs"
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
          <div className="flex flex-wrap gap-2 py-4" aria-label="链路控制">
            {nodePairs(state.nodes).map(([a, b]) => (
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
        <div className="mb-4 flex min-h-44 items-center justify-center rounded-lg border border-dashed bg-muted/30 p-6 text-center text-xs text-muted-foreground">
          等待实时集群状态
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          disabled={!access.canOperate || !state || mutation.isPending}
          onClick={() =>
            mutation.mutate({
              kind: "network",
              links: state!.nodes.map(() => state!.nodes.map(() => true)),
            })
          }
        >
          恢复全部连通
        </Button>
        <Dialog
          open={confirm}
          onOpenChange={(value) => {
            if (!mutation.isPending) {
              mutation.reset();
              setConfirm(value);
            }
          }}
        >
          <DialogTrigger
            render={<Button variant="outline" disabled={!access.canReset || mutation.isPending} />}
          >
            <RotateCcw />
            重置集群
          </DialogTrigger>
          <DialogContent
            showCloseButton={false}
            className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
          >
            <div className="flex items-center justify-between gap-4">
              <DialogTitle>重置共享集群？</DialogTitle>
            </div>
            <DialogDescription>
              此操作将清空 KV、日志和事件，所有访客都会看到新的集群。当前管理员会话保留。
            </DialogDescription>
            {mutation.error && (
              <p role="alert" className="text-xs leading-6 text-destructive">
                {errorMessage(mutation.error)}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              <DialogClose render={<Button variant="outline" disabled={mutation.isPending} />}>
                取消
              </DialogClose>
              <Button
                variant="destructive"
                disabled={!access.canReset || mutation.isPending}
                onClick={() => mutation.mutate({ kind: "reset" })}
              >
                {mutation.isPending ? "正在重置…" : "确认清空并重置"}
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      </div>
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {access.reason} 节点角色是本地认知，分区时可能出现多个 Leader。
      </p>
      {mutation.isPending && (
        <p role="status" className="mt-3 text-xs leading-6 text-primary">
          正在操作，等待服务端状态确认…
        </p>
      )}
      {mutation.isSuccess && (
        <p role="status" className="mt-3 text-xs leading-6 text-primary">
          操作已由服务端状态确认
        </p>
      )}
      {mutation.error && !confirm && (
        <p role="alert" className="text-xs leading-6 text-destructive">
          {errorMessage(mutation.error)}
        </p>
      )}
    </Panel>
  );
}
