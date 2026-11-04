import { createFileRoute, Link } from "@tanstack/react-router";
import { Panel } from "@/components/console/panel";
export const Route = createFileRoute("/about")({ component: About });
function About() {
  return (
    <div className="console-page about-page">
      <div className="page-heading">
        <div>
          <span className="eyebrow">BEHIND THE CONSENSUS</span>
          <h1>架构与演示边界</h1>
          <p>一个进程，三个独立节点，一条经过多数派的请求路径。</p>
        </div>
      </div>
      <Panel title="从请求到共识" eyebrow="DATA FLOW">
        <ol className="architecture-flow">
          <li>管理员 HTTP 请求</li>
          <li>有期限客户端 · Leader 查找</li>
          <li>RSM 等待 · Raft 多数派提交</li>
          <li>KV 有序应用 · 返回结果</li>
        </ol>
        <p>
          正式 Get 和条件 Put 都通过 Raft
          日志，并等待状态机应用。版本以十进制字符串传输，避免精度丢失。
        </p>
      </Panel>
      <Panel title="观察不改变共识" eyebrow="OBSERVABILITY">
        <p>
          状态与 SSE 读取节点副本，不提交日志。节点角色是本地认知，分区时允许多个节点自认为
          Leader。调试副本可能滞后，不能代替正式一致性读取。
        </p>
      </Panel>
      <Panel title="恢复、权限与限制" eyebrow="DEMO BOUNDARIES">
        <p>
          节点模拟重启保留该节点的内存存储；重置集群清空业务数据。平台进程重启清空数据和登录会话。本演示没有磁盘持久化。
        </p>
        <p>
          管理员操作共享集群，访客只能观察。所有业务数据公开；服务端执行权限、同源检查、容量与速率限制。写入结果未知不代表写入失败，应重新读取核对。
        </p>
        <p>预设演示流程将在后续阶段接入。当前可观察与操作的行为来自真实后端状态。</p>
        <Link to="/" className="text-link">
          返回控制台 →
        </Link>
      </Panel>
    </div>
  );
}
