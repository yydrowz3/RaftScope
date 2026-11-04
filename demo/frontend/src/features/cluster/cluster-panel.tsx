import { useTranslation } from "react-i18next";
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
  const { t } = useTranslation();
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
          {t(
            stale
              ? "Network topology of {{count}} nodes (stale data)"
              : "Network topology of {{count}} nodes",
            { count: nodes.length },
          )}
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
              <title>
                {t(
                  connected ? "Link {{a}} ↔ {{b}}: connected" : "Link {{a}} ↔ {{b}}: disconnected",
                  { a, b },
                )}
              </title>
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
              {n.running ? roles[n.role] : t("Stopped")}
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
        <span>{t("Dashed / disconnected link")}</span>
      </div>
    </div>
  );
}
export function ClusterPanel() {
  const { t, i18n } = useTranslation();
  const state = useCluster((s) => s.state);
  const access = useAccess();
  const [confirm, setConfirm] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const mutation = useMutation({
    mutationFn: async (action: Control) => {
      if (!access.authenticated || !access.live || (access.busy && action.kind !== "reset"))
        throw new Error("Your session or cluster state does not allow this operation.");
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
      title={t("Cluster topology")}
      eyebrow={t("01 / CLUSTER")}
      aside={
        <Badge variant="outline" className="gap-1.5 font-mono text-[10px]">
          {t("{{online}} / {{total}} online", {
            online: state?.nodes.filter((n) => n.running).length ?? "—",
            total: state?.nodes.length ?? "—",
          })}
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
                aria-label={t("Node {{id}}", { id: n.id })}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <h3>{t("Node {{id}}", { id: n.id })}</h3>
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
                    {n.running
                      ? roles[n.role]
                      : t("Stopped · last role {{role}}", { role: roles[n.role] })}
                  </span>
                </div>
                <dl>
                  <div>
                    <dt>Term</dt>
                    <dd>{n.term}</dd>
                  </div>
                  <div>
                    <dt>{t("Committed")}</dt>
                    <dd>{n.commitIndex}</dd>
                  </div>
                  <div>
                    <dt>{t("Applied")}</dt>
                    <dd>{n.lastApplied}</dd>
                  </div>
                  <div>
                    <dt>{t("Snapshot / term")}</dt>
                    <dd>
                      {n.snapshotIndex} / {n.snapshotTerm}
                    </dd>
                  </div>
                  <div>
                    <dt>{t("State bytes")}</dt>
                    <dd>{n.stateBytes.toLocaleString(i18n.language)}</dd>
                  </div>
                  <div>
                    <dt>{t("Snapshot bytes")}</dt>
                    <dd>{n.snapshotBytes.toLocaleString(i18n.language)}</dd>
                  </div>
                </dl>
                <Button
                  variant="outline"
                  size="sm"
                  className="w-full text-xs"
                  aria-label={t(n.running ? "Stop node {{id}}" : "Start node {{id}}", { id: n.id })}
                  disabled={!access.canOperate || mutation.isPending}
                  onClick={() => mutation.mutate({ kind: n.running ? "stop" : "start", id: n.id })}
                >
                  {n.running ? <Square /> : <Play />}
                  {n.running ? t("Stop node") : t("Start node")}
                </Button>
              </article>
            ))}
          </div>
          <div className="flex flex-wrap gap-2 py-4" aria-label={t("Link controls")}>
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
                {t(
                  state.network.links[a][b]
                    ? "Disconnect link {{a}} ↔ {{b}}"
                    : "Restore link {{a}} ↔ {{b}}",
                  { a, b },
                )}
              </Button>
            ))}
          </div>
        </>
      ) : (
        <div className="mb-4 flex min-h-44 items-center justify-center rounded-lg border border-dashed bg-muted/30 p-6 text-center text-xs text-muted-foreground">
          {t("Waiting for live cluster state")}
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
          {t("Restore all links")}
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
            <RotateCcw /> {t("Reset cluster")}
          </DialogTrigger>
          <DialogContent
            showCloseButton={false}
            className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
          >
            <div className="flex items-center justify-between gap-4">
              <DialogTitle>{t("Reset the shared cluster?")}</DialogTitle>
            </div>
            <DialogDescription>
              {t(
                "This clears KV data, logs and events for all visitors. Your administrator session is retained.",
              )}
            </DialogDescription>
            {mutation.error && (
              <p role="alert" className="text-xs leading-6 text-destructive">
                {errorMessage(mutation.error, t)}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              <DialogClose render={<Button variant="outline" disabled={mutation.isPending} />}>
                {t("Cancel")}
              </DialogClose>
              <Button
                variant="destructive"
                disabled={!access.canReset || mutation.isPending}
                onClick={() => mutation.mutate({ kind: "reset" })}
              >
                {mutation.isPending ? t("Resetting…") : t("Confirm clear and reset")}
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      </div>
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {access.reason}{" "}
        {t("Roles reflect each node's local view; a partition may show multiple Leaders.")}
      </p>
      {mutation.isPending && (
        <p role="status" className="mt-3 text-xs leading-6 text-primary">
          {t("Waiting for server state confirmation…")}
        </p>
      )}
      {mutation.isSuccess && (
        <p role="status" className="mt-3 text-xs leading-6 text-primary">
          {t("Operation confirmed by server state")}
        </p>
      )}
      {mutation.error && !confirm && (
        <p role="alert" className="text-xs leading-6 text-destructive">
          {errorMessage(mutation.error, t)}
        </p>
      )}
    </Panel>
  );
}
