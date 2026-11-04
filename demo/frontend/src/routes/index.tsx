import { Trans, useTranslation } from "react-i18next";
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert";
import { Info } from "lucide-react";
import { ScenarioPanel } from "@/features/scenarios/scenario-panel";
import { KVPanel } from "@/features/kv/kv-panel";
import { useCluster } from "@/stores/cluster";
import { ClusterPanel } from "@/features/cluster/cluster-panel";
import { ClusterSummary, ConnectionStatus, ResetNotice } from "@/features/connection/status";
import { createFileRoute } from "@tanstack/react-router";
import { LogPanel } from "@/features/logs/log-panel";
import { TimelinePanel } from "@/features/timeline/timeline-panel";

export const Route = createFileRoute("/")({ component: Console });
function Console() {
  const { t } = useTranslation();
  const generation = useCluster((s) => s.generation);
  return (
    <div className="mx-auto max-w-[1600px] space-y-6 px-4 py-6 lg:px-8 lg:py-8">
      <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center [&_h1]:my-2 [&_h1]:text-3xl [&_h1]:font-semibold [&_h1]:tracking-tight [&_p]:text-sm [&_p]:leading-6 [&_p]:text-muted-foreground">
        <div>
          <span className="font-mono text-[10px] tracking-widest text-muted-foreground">
            {t("DISTRIBUTED SYSTEMS / LIVE WORKSPACE")}
          </span>
          <h1>
            <Trans
              t={t}
              i18nKey="hero.title"
              components={{ accent: <span className="text-primary" /> }}
            />
          </h1>
          <p>
            {t(
              "Observe elections, log replication and state machines as five nodes reach agreement.",
            )}
          </p>
        </div>
        <ConnectionStatus />
      </div>
      <Alert role="note" className="border-primary/20 bg-primary/5">
        <Info className="text-primary" />
        <AlertTitle>{t("Public demo environment")}</AlertTitle>
        <AlertDescription className="text-xs leading-6">
          {t(
            "All data is visible to visitors. Restarting the platform clears data and sessions. Do not enter private information.",
          )}
        </AlertDescription>
      </Alert>
      <ResetNotice />
      <ClusterSummary />
      <ScenarioPanel />
      <div className="grid min-w-0 items-start gap-6 xl:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]">
        <ClusterPanel key={generation} />
        <KVPanel key={`kv-${generation}`} />
        <LogPanel />
        <TimelinePanel key={`timeline-${generation}`} />
      </div>
    </div>
  );
}
