import { KVPanel } from "@/features/kv/kv-panel";
import { useCluster } from "@/stores/cluster";
import { ClusterPanel } from "@/features/cluster/cluster-panel";
import { ClusterSummary, ConnectionStatus, ResetNotice } from "@/features/connection/status";
import { createFileRoute } from "@tanstack/react-router";
import { Panel } from "@/components/console/panel";

export const Route = createFileRoute("/")({ component: Console });
function Console() {
  const generation = useCluster((s) => s.generation);
  return (
    <div className="console-page">
      <div className="page-heading">
        <div>
          <span className="eyebrow">DISTRIBUTED SYSTEMS / LIVE WORKSPACE</span>
          <h1>
            让共识<span className="accent-text">看得见。</span>
          </h1>
          <p>观察选举、日志复制与状态机，探索三个节点如何达成一致。</p>
        </div>
        <ConnectionStatus />
      </div>
      <div className="notice">
        <span>公开演示环境</span>
        所有数据对访客可见。平台重启会清空数据和登录会话，请勿输入私密信息。
      </div>
      <ResetNotice />
      <ClusterSummary />
      <div className="console-grid">
        <ClusterPanel key={generation} />
        <KVPanel key={`kv-${generation}`} />
        <Panel id="logs" title="复制日志" eyebrow="03 / REPLICATED LOG">
          <div className="empty-state">等待节点日志</div>
        </Panel>
        <Panel id="timeline" title="事件时间线" eyebrow="04 / TIMELINE">
          <div className="empty-state">真实事件将在这里出现</div>
        </Panel>
      </div>
    </div>
  );
}
