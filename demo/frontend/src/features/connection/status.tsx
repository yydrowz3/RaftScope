import { useCluster } from "@/stores/cluster";
import { Badge } from "@/components/ui/badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { cn } from "@/lib/utils";

export function ConnectionStatus() {
  const connection = useCluster((s) => s.connection);
  const hasState = useCluster((s) => s.state !== null);
  const live = connection === "live";
  const label = live ? "实时连接" : hasState ? "连接中断 · 数据已过期" : "正在连接集群…";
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
  const state = useCluster((s) => s.state);
  if (!state)
    return (
      <p className="py-4 text-xs text-muted-foreground">
        等待服务端首次状态，页面不会生成模拟集群数据。
      </p>
    );
  const metrics = [
    {
      label: "运行节点",
      value: state.nodes.filter((n) => n.running).length,
      suffix: ` / ${state.nodes.length}`,
    },
    {
      label: "本地 Leader",
      value: state.nodes.filter((n) => n.running && n.role === "leader").length,
      suffix: " 个",
    },
    { label: "最高任期", value: Math.max(...state.nodes.map((n) => n.term)), suffix: "" },
    {
      label: "RPC 成功 / 发送",
      value: state.network.succeeded,
      suffix: ` / ${state.network.sent}`,
    },
  ];
  return (
    <div
      aria-label="集群概览"
      className="grid min-w-0 grid-cols-2 gap-3 lg:grid-cols-[repeat(4,minmax(0,1fr))_minmax(0,1.5fr)]"
    >
      {metrics.map((metric) => (
        <Card key={metric.label} size="sm" className="min-w-0 shadow-none">
          <CardContent>
            <span className="mb-2 block text-[11px] text-muted-foreground">{metric.label}</span>
            <strong className="font-mono text-2xl font-medium tabular-nums">
              {metric.value}
              <small className="text-xs font-normal text-muted-foreground">{metric.suffix}</small>
            </strong>
          </CardContent>
        </Card>
      ))}
      <Card size="sm" className="col-span-2 min-w-0 shadow-none lg:col-span-1">
        <CardContent>
          <span className="mb-3 block text-[11px] text-muted-foreground">集群 ID</span>
          <code className="block truncate text-xs text-primary" title={state.clusterId}>
            {state.clusterId}
          </code>
        </CardContent>
      </Card>
    </div>
  );
}
export function ResetNotice() {
  const visible = useCluster((s) => s.resetNotice);
  const dismiss = useCluster((s) => s.dismissReset);
  return visible ? (
    <Alert role="status" className="border-primary/20 bg-primary/5">
      <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-xs">
        集群已更换，旧事件、请求展示与日志选择已清理。
        <Button variant="link" size="sm" onClick={dismiss}>
          知道了
        </Button>
      </AlertDescription>
    </Alert>
  ) : null;
}
