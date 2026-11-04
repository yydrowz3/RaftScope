import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { cn } from "@/lib/utils";
import { useEffect, useRef } from "react";
import { useMutation } from "@tanstack/react-query";
import { ArrowUpRight, Flag, GitBranch, Layers3, ShieldCheck, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Panel } from "@/components/console/panel";
import { errorMessage, request } from "@/api/http";
import { useAccess } from "@/features/auth/access";
import { useCluster } from "@/stores/cluster";
import type { ScenarioId, ScenarioState, ScenarioStatus } from "@/types/api";

const choices = [
  {
    id: "election-replication",
    name: "选举与复制",
    description: "选出 Leader，提交写入并核对三副本。",
    icon: Flag,
  },
  {
    id: "leader-failover",
    name: "Leader 故障切换",
    description: "停止 Leader，验证新多数派继续服务。",
    icon: ShieldCheck,
  },
  {
    id: "network-partition",
    name: "网络分区",
    description: "隔离旧 Leader，观察少数派与多数派。",
    icon: GitBranch,
  },
  {
    id: "snapshot-catchup",
    name: "快照追赶",
    description: "分批写入触发快照，恢复落后节点。",
    icon: Layers3,
  },
] as const;
const statuses: Record<ScenarioStatus, string> = {
  idle: "尚未运行",
  running: "运行中",
  cancelling: "取消并恢复中",
  completed: "已完成",
  failed: "未完成",
  cancelled: "已取消",
};

export function ScenarioPanel() {
  const scenario = useCluster((s) => s.state?.scenario);
  const access = useAccess();
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const mutation = useMutation({
    mutationFn: async (id: ScenarioId | null) => {
      if (!access.authenticated || (id !== null && !access.canOperate))
        throw new Error("当前身份或集群状态不允许操作");
      const current = new AbortController();
      controller.current = current;
      const timer = setTimeout(() => current.abort(), 5000);
      try {
        // Responses acknowledge commands. All shared run state continues to come from SSE.
        await request<ScenarioState>(id === null ? "/scenarios/current" : "/scenarios", {
          method: id === null ? "DELETE" : "POST",
          body: id === null ? undefined : JSON.stringify({ id }),
          signal: current.signal,
        });
      } finally {
        clearTimeout(timer);
      }
    },
    gcTime: 0,
  });
  const busy = scenario?.status === "running" || scenario?.status === "cancelling";
  return (
    <Panel
      id="scenarios"
      title="预设演示"
      eyebrow="GUIDED EXPERIMENTS / 真实集群"
      className="mb-6"
      aside={
        <Badge
          variant="outline"
          aria-label="演示状态"
          className={cn(
            "text-[10px]",
            scenario?.status === "failed" ? "text-destructive" : "text-primary",
          )}
        >
          {statuses[scenario?.status ?? "idle"]}
        </Badge>
      }
    >
      <p className="mb-4 text-xs leading-6 text-muted-foreground">
        每次运行会新建集群并清空当前数据，影响所有访客。流程按真实提交和应用推进，单步最多 10 秒。
      </p>
      <div className="grid grid-cols-1 gap-3 min-[400px]:grid-cols-2 xl:grid-cols-4">
        {choices.map((choice, index) => (
          <button
            key={choice.id}
            className={cn(
              "group flex h-auto min-w-0 flex-col items-stretch gap-0 rounded-lg border bg-card p-4 text-left transition-colors hover:border-primary/50 hover:bg-primary/5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-default disabled:opacity-60 [&>div]:mb-4 [&>div]:flex [&>div]:items-center [&>div]:gap-2 [&>div]:text-primary [&_svg]:size-4 [&>div>span]:font-mono [&>div>span]:text-[10px] [&>div>svg:last-child]:ml-auto [&>strong]:text-xs [&>strong]:font-medium [&>p]:mt-2 [&>p]:text-[11px] [&>p]:leading-5 [&>p]:text-muted-foreground",
              scenario?.id === choice.id && "border-primary/60 bg-primary/5",
            )}
            aria-label={`运行${choice.name}`}
            disabled={!access.canOperate || mutation.isPending}
            onClick={() => mutation.mutate(choice.id)}
          >
            <div>
              <choice.icon />
              <span>0{index + 1}</span>
              <ArrowUpRight />
            </div>
            <strong>{choice.name}</strong>
            <p>{choice.description}</p>
          </button>
        ))}
      </div>
      {scenario?.runId && (
        <div
          className="mt-5 rounded-lg border bg-muted/30 p-4 [&>small]:mt-3 [&>small]:block [&>small]:font-mono [&>small]:text-[10px] [&>small]:wrap-anywhere [&>small]:text-muted-foreground"
          aria-label="演示运行状态"
        >
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm [&>span]:text-xs [&>span]:text-muted-foreground [&>p]:text-xs [&>p]:text-muted-foreground">
            <strong>{scenario.name}</strong>
            <span>
              {scenario.stepIndex} / {scenario.totalSteps} 步 ·{" "}
              {Math.round(scenario.progress * 100)}%
            </span>
          </div>
          <Progress
            value={Math.round(scenario.progress * 100)}
            aria-label="演示进度"
            className="my-4"
          />
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm [&>span]:text-xs [&>span]:text-muted-foreground [&>p]:text-xs [&>p]:text-muted-foreground">
            <p>{scenario.step || "等待执行"}</p>
            {busy && (
              <Button
                size="sm"
                variant="outline"
                disabled={
                  !access.authenticated || scenario.status === "cancelling" || mutation.isPending
                }
                onClick={() => mutation.mutate(null)}
              >
                <Square />
                {scenario.status === "cancelling" || mutation.isPending
                  ? "正在恢复…"
                  : "取消并恢复"}
              </Button>
            )}
          </div>
          {scenario.reason && (
            <p
              className={
                scenario.status === "failed"
                  ? "text-xs leading-6 text-destructive"
                  : "mt-3 text-xs leading-6 text-muted-foreground"
              }
              role={scenario.status === "failed" ? "alert" : "status"}
            >
              {scenario.reason}
            </p>
          )}
          <small>运行 {scenario.runId}</small>
        </div>
      )}
      {mutation.isPending && (
        <p className="mt-3 text-xs leading-6 text-primary" role="status">
          {mutation.variables === null ? "正在请求取消并等待恢复…" : "正在启动新的演示集群…"}
        </p>
      )}
      {mutation.error && (
        <p role="alert" className="text-xs leading-6 text-destructive">
          请求未获确认：{errorMessage(mutation.error)}。请核对实时运行状态。
        </p>
      )}
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {access.reason} 取消或失败会恢复网络和节点，保留已提交数据。注销不会终止演示。
      </p>
    </Panel>
  );
}
