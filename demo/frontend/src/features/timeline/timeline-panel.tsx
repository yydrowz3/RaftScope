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
      title="事件时间线"
      eyebrow="04 / TIMELINE"
      className="col-span-full"
      aside={
        <Badge variant="outline" className="gap-1.5 font-mono text-[10px]">
          {filtered.length} / {events.length} 事件
        </Badge>
      }
    >
      <div className="mb-4 flex flex-wrap items-end gap-3 [&_label]:grid [&_label]:min-w-32 [&_label]:gap-2 [&_label]:text-xs [&_label]:text-muted-foreground [&>button]:ml-auto">
        <label>
          节点筛选
          <NativeSelect
            aria-label="节点筛选"
            value={node}
            onChange={(e) => setNode(e.target.value)}
          >
            <NativeSelectOption value="all">全部节点</NativeSelectOption>
            <NativeSelectOption value="cluster">集群事件</NativeSelectOption>
            {nodes.map(({ id }) => (
              <NativeSelectOption key={id} value={id}>
                节点 {id}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </label>
        <label>
          类型筛选
          <NativeSelect
            aria-label="类型筛选"
            value={type}
            onChange={(e) => setType(e.target.value)}
          >
            <NativeSelectOption value="all">全部类型</NativeSelectOption>
            {Object.entries(eventLabels).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {label}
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
          {paused ? "恢复自动滚动" : "暂停自动滚动"}
        </Button>
      </div>
      {paused && (
        <p className="mt-3 text-xs leading-6 text-muted-foreground">
          已暂停自动滚动；事件仍在接收，缓存继续裁剪。
        </p>
      )}
      <div
        className="h-[300px] overflow-auto border-t [overflow-anchor:none] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        ref={viewport}
        role="region"
        aria-label="时间线滚动区域"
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
            {events.length ? "当前筛选下没有事件" : "等待真实集群事件"}
          </p>
        )}
      </div>
      {events.length >= 500 && (
        <p className="mt-3 text-xs leading-6 text-amber-800 dark:text-amber-300">
          仅保留最近 500 条事件，更早事件已截断；暂停滚动不会保留过期事件。
        </p>
      )}
    </Panel>
  );
}

// Event objects remain stable as the bounded history advances. Keep existing
// rows out of the render path when SSE appends or replays another event.
const TimelineEvent = memo(function TimelineEvent({ event: e }: { event: ClusterEvent }) {
  return (
    <li>
      <div className="grid content-start gap-1 font-mono text-[10px] text-muted-foreground">
        <time dateTime={e.time}>
          {new Date(e.time).toLocaleTimeString("zh-CN", { hour12: false })}
        </time>
        <span>#{e.sequence}</span>
      </div>
      <div className="min-w-0 [&>div]:flex [&>div]:flex-wrap [&>div]:gap-2 [&>p]:mt-1.5 [&>p]:text-xs [&>p]:leading-6 [&>p]:wrap-anywhere [&>p]:text-muted-foreground">
        <div>
          <span className="text-xs font-medium">{eventLabels[e.type as EventType] ?? e.type}</span>
          <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">
            {e.nodeId === null ? "集群" : `节点 ${e.nodeId}`}
          </span>
        </div>
        <p>{e.summary}</p>
      </div>
    </li>
  );
});
