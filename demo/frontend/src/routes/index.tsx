import { ClusterSummary, ConnectionStatus, ResetNotice } from "@/features/connection/status";
import { createFileRoute } from "@tanstack/react-router";
import { Panel } from "@/components/console/panel";
import { Button } from "@/components/ui/button";

export const Route = createFileRoute("/")({ component: Console });
function Console() {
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
        <Panel
          id="cluster"
          title="集群拓扑"
          eyebrow="01 / CLUSTER"
          aside={<span className="badge">3 节点</span>}
        >
          <div className="empty-state">等待实时集群状态</div>
          <div className="panel-actions">
            <Button disabled variant="outline">
              恢复全部连通
            </Button>
            <Button disabled variant="outline">
              重置集群
            </Button>
          </div>
          <p className="permission-note">管理操作需要管理员身份；集群状态由服务端确认。</p>
        </Panel>
        <Panel id="kv" title="KV 操作台" eyebrow="02 / KEY VALUE">
          <div className="empty-state">条件写入 · 一致性读取</div>
          <Button disabled variant="outline">
            提交 KV 操作
          </Button>
          <p className="permission-note">访客可以观察结果，正式 Get / Put 需要管理员身份。</p>
        </Panel>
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
