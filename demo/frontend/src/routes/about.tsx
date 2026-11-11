import { useTranslation } from "react-i18next";
import { createFileRoute, Link } from "@tanstack/react-router";
import { Panel } from "@/components/console/panel";
export const Route = createFileRoute("/about")({ component: About });
function About() {
  const { t } = useTranslation();
  return (
    <div className="mx-auto grid max-w-[1100px] gap-6 px-4 py-6 lg:px-8 lg:py-8 [&_[data-slot=card-content]>p]:mb-4 [&_[data-slot=card-content]>p]:text-sm [&_[data-slot=card-content]>p]:leading-7 [&_[data-slot=card-content]>p]:text-muted-foreground">
      <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center [&_h1]:my-2 [&_h1]:text-3xl [&_h1]:font-semibold [&_h1]:tracking-tight [&_p]:text-sm [&_p]:leading-6 [&_p]:text-muted-foreground">
        <div>
          <span className="font-mono text-[10px] tracking-widest text-muted-foreground">
            {t("BEHIND THE CONSENSUS")}
          </span>
          <h1>{t("Architecture and demo boundaries")}</h1>
          <p>{t("One process, five independent nodes, one request path through a majority.")}</p>
        </div>
      </div>
      <Panel title={t("From request to consensus")} eyebrow={t("DATA FLOW")}>
        <ol className="mb-5 grid list-inside list-[decimal-leading-zero] gap-3 sm:grid-cols-2 xl:grid-cols-4 [&>li]:rounded-lg [&>li]:border [&>li]:bg-primary/5 [&>li]:p-4 [&>li]:text-xs [&>li]:leading-7 [&>li]:text-primary">
          <li>{t("Administrator HTTP request")}</li>
          <li>{t("Bounded client · Leader discovery")}</li>
          <li>{t("RSM wait · Raft majority commit")}</li>
          <li>{t("Ordered KV application · return result")}</li>
        </ol>
        <p>
          {t(
            "Consistent Get and conditional Put both use the Raft log and wait for state machine application. Versions travel as decimal strings to avoid precision loss.",
          )}
        </p>
      </Panel>
      <Panel title={t("Observation does not change consensus")} eyebrow={t("OBSERVABILITY")}>
        <p>
          {t(
            "State and SSE read node replicas without committing logs. Roles reflect local views, so a partition can show multiple Leaders. Debug replicas may lag and cannot replace consistent reads.",
          )}
        </p>
      </Panel>
      <Panel title={t("Running experiments")} eyebrow={t("GUIDED EXPERIMENTS")}>
        <ol className="list-decimal space-y-3 pl-5 text-sm leading-7 text-muted-foreground">
          <li>
            {t(
              "Sign in as administrator and choose election, failover, partition or snapshot catch-up. Each run creates a new cluster and clears current data.",
            )}
          </li>
          <li>
            {t(
              "Observe real steps, topology, commit/applied indexes and the timeline. Snapshot batches share the 5-operations-per-second limit and take longer.",
            )}
          </li>
          <li>
            {t(
              "Manual KV, node and network controls pause during a run. Cancel and recover, or confirm a reset. Visitors can watch; signing out does not stop the run.",
            )}
          </li>
          <li>
            {t(
              "Manual reads and writes resume after completion or recovery. Verify unknown writes with a consistent read. Cancellation and failure retain committed data and restore the network and nodes.",
            )}
          </li>
        </ol>
      </Panel>
      <Panel title={t("Recovery, access and limits")} eyebrow={t("DEMO BOUNDARIES")}>
        <p>
          {t(
            "Simulated node restarts retain node memory; resetting the cluster clears application data. Restarting the process clears data and sessions. This demo has no disk persistence.",
          )}
        </p>
        <p>
          {t(
            "Administrators control the shared cluster; visitors observe. All application data is public. The server enforces access, allowed origins, capacity and rate limits. An unknown write outcome does not mean failure; read again to verify.",
          )}
        </p>
        <p>
          {t(
            "All five nodes run in one Go process. Start and stop affect in-process node instances. Partitions use a cancellable in-memory RPC link matrix; these are not five separate OS processes.",
          )}
        </p>
        <Link
          to="/"
          className="text-primary underline underline-offset-4 hover:text-primary/80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
        >
          {t("Back to console →")}
        </Link>
      </Panel>
    </div>
  );
}
