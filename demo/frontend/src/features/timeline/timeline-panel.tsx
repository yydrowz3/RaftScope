import { localizedMessage } from "@/i18n";
import { useTranslation } from "react-i18next";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Badge } from "@/components/ui/badge";
import { memo, useEffect, useRef, useState } from "react";
import { Pause, Play } from "lucide-react";
import { Panel } from "@/components/console/panel";
import { Button } from "@/components/ui/button";
import { useCluster } from "@/stores/cluster";
import { eventLabels } from "./event-types";
import type { ClusterEvent, EventType } from "@/types/api";
export function TimelinePanel() {
  const { t } = useTranslation();
  const state = useCluster((s) => s.state);
  const nodes = state?.nodes ?? [];
  const events = useCluster((s) => s.events);
  const [node, setNode] = useState("all");
  const [type, setType] = useState("all");
  const [paused, setPaused] = useState(false);
  const viewport = useRef<HTMLDivElement>(null);
  const filtered = events.filter(
    (e) =>
      (node === "all" || (node === "cluster" ? e.nodeId === null : String(e.nodeId) === node)) &&
      (type === "all" || e.type === type),
  );
  useEffect(() => {
    if (!paused && viewport.current) viewport.current.scrollTop = viewport.current.scrollHeight;
  }, [events, node, type, paused]);
  return (
    <Panel
      id="timeline"
      title={t("Event timeline")}
      eyebrow={t("04 / TIMELINE")}
      className="col-span-full"
      aside={
        <Badge variant="outline" className="gap-1.5 font-mono text-[10px]">
          {t("{{filtered}} / {{total}} events", {
            filtered: filtered.length,
            total: events.length,
          })}
        </Badge>
      }
    >
      <div className="mb-4 flex flex-wrap items-end gap-3 [&_label]:grid [&_label]:min-w-32 [&_label]:gap-2 [&_label]:text-xs [&_label]:text-muted-foreground [&>button]:ml-auto">
        <label>
          {t("Filter by node")}{" "}
          <NativeSelect
            aria-label={t("Filter by node")}
            value={node}
            onChange={(e) => setNode(e.target.value)}
          >
            <NativeSelectOption value="all">{t("All nodes")}</NativeSelectOption>
            <NativeSelectOption value="cluster">{t("Cluster events")}</NativeSelectOption>
            {nodes.map(({ id }) => (
              <NativeSelectOption key={id} value={id}>
                {t("Node {{id}}", { id })}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </label>
        <label>
          {t("Filter by type")}{" "}
          <NativeSelect
            aria-label={t("Filter by type")}
            value={type}
            onChange={(e) => setType(e.target.value)}
          >
            <NativeSelectOption value="all">{t("All types")}</NativeSelectOption>
            {Object.entries(eventLabels).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {t(label)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </label>
        <Button
          size="sm"
          variant="outline"
          aria-pressed={paused}
          onClick={() => setPaused((value) => !value)}
        >
          {paused ? <Play /> : <Pause />}
          {paused ? t("Resume auto-scroll") : t("Pause auto-scroll")}
        </Button>
      </div>
      {paused && (
        <p className="mt-3 text-xs leading-6 text-muted-foreground">
          {t("Auto-scroll is paused; events are still received and history remains bounded.")}
        </p>
      )}
      <div
        className="h-[300px] overflow-auto border-t [overflow-anchor:none] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        ref={viewport}
        role="region"
        aria-label={t("Timeline scroll area")}
        tabIndex={0}
      >
        {filtered.length ? (
          <ol className="m-0 list-none px-1 [&>li]:grid [&>li]:grid-cols-[5rem_minmax(0,1fr)] [&>li]:gap-3 [&>li]:border-b [&>li]:py-3 sm:[&>li]:grid-cols-[7rem_minmax(0,1fr)]">
            {filtered.map((e) => (
              <TimelineEvent key={`${e.clusterId}:${e.sequence}`} event={e} />
            ))}
          </ol>
        ) : (
          <p className="py-5 text-xs leading-6 text-muted-foreground">
            {events.length
              ? t("No events match these filters")
              : t("Waiting for real cluster events")}
          </p>
        )}
      </div>
      {events.length >= 500 && (
        <p className="mt-3 text-xs leading-6 text-amber-800 dark:text-amber-300">
          {t(
            "Only the latest 500 events are retained. Pausing scroll does not preserve older events.",
          )}
        </p>
      )}
    </Panel>
  );
}

// Event objects remain stable as the bounded history advances. Keep existing
// rows out of the render path when SSE appends or replays another event.
const TimelineEvent = memo(function TimelineEvent({ event: e }: { event: ClusterEvent }) {
  const { t, i18n } = useTranslation();
  return (
    <li>
      <div className="grid content-start gap-1 font-mono text-[10px] text-muted-foreground">
        <time dateTime={e.time}>
          {new Date(e.time).toLocaleTimeString(i18n.language, { hour12: false })}
        </time>
        <span>#{e.sequence}</span>
      </div>
      <div className="min-w-0 [&>div]:flex [&>div]:flex-wrap [&>div]:gap-2 [&>p]:mt-1.5 [&>p]:text-xs [&>p]:leading-6 [&>p]:wrap-anywhere [&>p]:text-muted-foreground">
        <div>
          <span className="text-xs font-medium">
            {t(eventLabels[e.type as EventType] ?? e.type)}
          </span>
          <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
            {e.nodeId === null ? t("Cluster") : t("Node {{id}}", { id: e.nodeId })}
          </span>
        </div>
        <p>{localizedMessage(e.message, e.summary, t)}</p>
      </div>
    </li>
  );
});
