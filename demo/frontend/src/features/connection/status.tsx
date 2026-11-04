import { useTranslation } from "react-i18next";
import { useCluster } from "@/stores/cluster";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { cn } from "@/lib/utils";

export function ConnectionStatus() {
  const { t } = useTranslation();
  const connection = useCluster((s) => s.connection);
  const hasState = useCluster((s) => s.state !== null);
  const live = connection === "live";
  const label = live
    ? t("Live connection")
    : hasState
      ? t("Disconnected · stale data")
      : t("Connecting to cluster…");
  return (
    <Badge
      role="status"
      variant="outline"
      className={cn(
        "gap-2 px-3 py-1.5 text-[11px]",
        live
          ? "border-primary/30 text-primary"
          : "border-amber-600/30 text-amber-800 dark:text-amber-300",
      )}
    >
      <span className={cn("size-1.5 rounded-full", live ? "bg-primary" : "bg-amber-500")} />
      {label}
    </Badge>
  );
}
export function ClusterSummary() {
  const { t, i18n } = useTranslation();
  const state = useCluster((s) => s.state);
  if (!state)
    return (
      <p className="py-4 text-xs text-muted-foreground">
        {t("Waiting for the first server state. The page does not generate simulated data.")}
      </p>
    );
  const metrics = [
    {
      label: t("Running nodes"),
      value: state.nodes.filter((n) => n.running).length,
      suffix: ` / ${state.nodes.length}`,
    },
    {
      label: t("Local Leaders"),
      value: state.nodes.filter((n) => n.running && n.role === "leader").length,
      suffix: "",
    },
    {
      label: t("Highest term"),
      value: Math.max(...state.nodes.map((n) => n.term)),
      suffix: "",
      raw: true,
    },
    {
      label: t("RPC succeeded / sent"),
      value: state.network.succeeded,
      suffix: ` / ${state.network.sent.toLocaleString(i18n.language)}`,
    },
  ];
  return (
    <div
      aria-label={t("Cluster overview")}
      className="grid min-w-0 grid-cols-2 gap-3 lg:grid-cols-[repeat(4,minmax(0,1fr))_minmax(0,1.5fr)]"
    >
      {metrics.map((metric) => (
        <Card key={metric.label} size="sm" className="min-w-0 shadow-none">
          <CardContent>
            <span className="mb-2 block text-[11px] text-muted-foreground">{metric.label}</span>
            <strong className="font-mono text-2xl font-medium tabular-nums">
              {metric.raw ? metric.value : metric.value.toLocaleString(i18n.language)}
              <small className="text-xs font-normal text-muted-foreground">{metric.suffix}</small>
            </strong>
          </CardContent>
        </Card>
      ))}
      <Card size="sm" className="col-span-2 min-w-0 shadow-none lg:col-span-1">
        <CardContent>
          <span className="mb-3 block text-[11px] text-muted-foreground">{t("Cluster ID")}</span>
          <code className="block truncate text-xs text-primary" title={state.clusterId}>
            {state.clusterId}
          </code>
        </CardContent>
      </Card>
    </div>
  );
}
export function ResetNotice() {
  const { t } = useTranslation();
  const visible = useCluster((s) => s.resetNotice);
  const dismiss = useCluster((s) => s.dismissReset);
  return visible ? (
    <Alert role="status" className="border-primary/20 bg-primary/5">
      <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-xs">
        {t("The cluster changed. Previous events, request results and log selection were cleared.")}{" "}
        <Button variant="link" size="sm" onClick={dismiss}>
          {t("Dismiss")}
        </Button>
      </AlertDescription>
    </Alert>
  ) : null;
}
