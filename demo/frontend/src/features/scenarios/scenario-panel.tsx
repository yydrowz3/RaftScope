import { localizedMessage, scenarioNames } from "@/i18n";
import { useTranslation } from "react-i18next";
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
    name: "Election and replication",
    description: "Elect a Leader, commit a write and verify all five replicas.",
    icon: Flag,
  },
  {
    id: "leader-failover",
    name: "Leader failover",
    description: "Stop the Leader and verify the new majority keeps serving.",
    icon: ShieldCheck,
  },
  {
    id: "network-partition",
    name: "Network partition",
    description: "Isolate the old Leader and observe the minority and majority.",
    icon: GitBranch,
  },
  {
    id: "snapshot-catchup",
    name: "Snapshot catch-up",
    description: "Trigger a snapshot with batched writes and recover a lagging node.",
    icon: Layers3,
  },
] as const;
const statuses: Record<ScenarioStatus, string> = {
  idle: "Not started",
  running: "Running",
  cancelling: "Cancelling and recovering",
  completed: "Completed",
  failed: "Failed",
  cancelled: "Cancelled",
};

export function ScenarioPanel() {
  const { t } = useTranslation();
  const scenario = useCluster((s) => s.state?.scenario);
  const access = useAccess();
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const mutation = useMutation({
    mutationFn: async (id: ScenarioId | null) => {
      if (!access.authenticated || (id !== null && !access.canOperate))
        throw new Error("Your session or cluster state does not allow this operation.");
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
      title={t("Guided experiments")}
      eyebrow={t("GUIDED EXPERIMENTS / REAL CLUSTER")}
      className="mb-6"
      aside={
        <Badge
          variant="outline"
          aria-label={t("Experiment status")}
          className={cn(
            "text-[10px]",
            scenario?.status === "failed" ? "text-destructive" : "text-primary",
          )}
        >
          {t(statuses[scenario?.status ?? "idle"])}
        </Badge>
      }
    >
      <p className="mb-4 text-xs leading-6 text-muted-foreground">
        {t(
          "Each run creates a new cluster and clears current data for all visitors. Steps follow real commits and application, with a 10-second limit per step.",
        )}
      </p>
      <div className="grid grid-cols-1 gap-3 min-[400px]:grid-cols-2 xl:grid-cols-4">
        {choices.map((choice, index) => (
          <button
            key={choice.id}
            className={cn(
              "group flex h-auto min-w-0 flex-col items-stretch gap-0 rounded-lg border bg-card p-4 text-left transition-colors hover:border-primary/50 hover:bg-primary/5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-default disabled:opacity-60 [&>div]:mb-4 [&>div]:flex [&>div]:items-center [&>div]:gap-2 [&>div]:text-primary [&_svg]:size-4 [&>div>span]:font-mono [&>div>span]:text-[10px] [&>div>svg:last-child]:ml-auto [&>strong]:text-xs [&>strong]:font-medium [&>p]:mt-2 [&>p]:text-[11px] [&>p]:leading-5 [&>p]:text-muted-foreground",
              scenario?.id === choice.id && "border-primary/60 bg-primary/5",
            )}
            aria-label={t("Run {{name}}", { name: t(choice.name) })}
            disabled={!access.canOperate || mutation.isPending}
            onClick={() => mutation.mutate(choice.id)}
          >
            <div>
              <choice.icon />
              <span>0{index + 1}</span>
              <ArrowUpRight />
            </div>
            <strong>{t(choice.name)}</strong>
            <p>{t(choice.description)}</p>
          </button>
        ))}
      </div>
      {scenario?.runId && (
        <div
          className="mt-5 rounded-lg border bg-muted/30 p-4 [&>small]:mt-3 [&>small]:block [&>small]:font-mono [&>small]:text-[10px] [&>small]:wrap-anywhere [&>small]:text-muted-foreground"
          aria-label={t("Experiment run state")}
        >
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm [&>span]:text-xs [&>span]:text-muted-foreground [&>p]:text-xs [&>p]:text-muted-foreground">
            <strong>{scenario.id ? t(scenarioNames[scenario.id]) : scenario.name}</strong>
            <span>
              {t("Step {{step}} / {{total}} · {{progress}}%", {
                step: scenario.stepIndex,
                total: scenario.totalSteps,
                progress: Math.round(scenario.progress * 100),
              })}
            </span>
          </div>
          <Progress
            value={Math.round(scenario.progress * 100)}
            aria-label={t("Experiment progress")}
            className="my-4"
          />
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm [&>span]:text-xs [&>span]:text-muted-foreground [&>p]:text-xs [&>p]:text-muted-foreground">
            <p>{localizedMessage(scenario.stepMessage, scenario.step, t) || t("Waiting to run")}</p>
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
                  ? t("Recovering…")
                  : t("Cancel and recover")}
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
              {localizedMessage(scenario.reasonMessage, scenario.reason, t)}
            </p>
          )}
          <small>{t("Run {{id}}", { id: scenario.runId })}</small>
        </div>
      )}
      {mutation.isPending && (
        <p className="mt-3 text-xs leading-6 text-primary" role="status">
          {mutation.variables === null
            ? t("Requesting cancellation and waiting for recovery…")
            : t("Starting a new experiment cluster…")}
        </p>
      )}
      {mutation.error && (
        <p role="alert" className="text-xs leading-6 text-destructive">
          {t("Request unconfirmed: {{error}}. Check the live run status.", {
            error: errorMessage(mutation.error, t),
          })}
        </p>
      )}
      <p className="mt-3 text-xs leading-6 text-muted-foreground">
        {access.reason}{" "}
        {t(
          "Cancellation or failure restores the network and nodes while retaining committed data. Signing out does not stop the experiment.",
        )}
      </p>
    </Panel>
  );
}
