import { createFileRoute, Link } from "@tanstack/react-router";
import { Panel } from "@/components/console/panel";
export const Route = createFileRoute("/about")({ component: About });
function About() {
  return (
    <div className="mx-auto grid max-w-[1100px] gap-6 px-4 py-6 lg:px-8 lg:py-8 [&_[data-slot=card-content]>p]:mb-4 [&_[data-slot=card-content]>p]:text-sm [&_[data-slot=card-content]>p]:leading-7 [&_[data-slot=card-content]>p]:text-muted-foreground">
      <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center [&_h1]:my-2 [&_h1]:text-3xl [&_h1]:font-semibold [&_h1]:tracking-tight [&_p]:text-sm [&_p]:leading-6 [&_p]:text-muted-foreground">
        <div>
          <span className="font-mono text-[10px] tracking-widest text-muted-foreground">
            BEHIND THE CONSENSUS
          </span>
          <h1>架构与演示边界</h1>
          <p>一个进程，五个独立节点，一条经过多数派的请求路径。</p>
        </div>
      </div>
      <Panel title="从请求到共识" eyebrow="DATA FLOW">
        <ol className="mb-5 grid list-inside list-[decimal-leading-zero] gap-3 sm:grid-cols-2 xl:grid-cols-4 [&>li]:rounded-lg [&>li]:border [&>li]:bg-primary/5 [&>li]:p-4 [&>li]:text-xs [&>li]:leading-7 [&>li]:text-primary">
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
      <Panel title="如何运行演示" eyebrow="GUIDED EXPERIMENTS">
        <ol className="list-decimal space-y-3 pl-5 text-sm leading-7 text-muted-foreground">
          <li>
            管理员登录，选择选举复制、故障切换、网络分区或快照追赶。每次都会新建集群并清空当前数据。
          </li>
          <li>
            观察真实步骤、拓扑、提交/应用索引与时间线；快照流程按批次制造日志，共用每秒 5
            次的限流，耗时会更长。
          </li>
          <li>
            运行期间暂停手动
            KV、节点与网络控制；可取消并恢复，或确认重置。访客只能观看，管理员注销后演示仍继续。
          </li>
          <li>
            完成或清理后可继续手动读写。结果未知的写入应正式读取核对；取消与失败保留已提交数据，恢复网络和节点。
          </li>
        </ol>
      </Panel>
      <Panel title="恢复、权限与限制" eyebrow="DEMO BOUNDARIES">
        <p>
          节点模拟重启保留该节点的内存存储；重置集群清空业务数据。平台进程重启清空数据和登录会话。本演示没有磁盘持久化。
        </p>
        <p>
          管理员操作共享集群，访客只能观察。所有业务数据公开；服务端执行权限、同源检查、容量与速率限制。写入结果未知不代表写入失败，应重新读取核对。
        </p>
        <p>
          五个节点运行在同一个 Go 进程中。启停只作用于应用内节点实例，网络分区由可取消的内存 RPC
          双向连通矩阵模拟，不代表五个独立操作系统进程。
        </p>
        <Link
          to="/"
          className="text-primary underline underline-offset-4 hover:text-primary/80 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
        >
          返回控制台 →
        </Link>
      </Panel>
    </div>
  );
}
