import type { EventType } from "@/types/api";
export const eventLabels: Record<EventType, string> = {
  "role-changed": "角色变化",
  "log-appended": "日志追加",
  committed: "多数派提交",
  applied: "状态机应用",
  "snapshot-created": "快照建立",
  "snapshot-installed": "快照安装",
  "node-started": "节点启动",
  "node-stopped": "节点停止",
  "network-changed": "网络变更",
  "cluster-reset": "集群重置",
  "operation-finished": "操作完成",
  "scenario-step": "演示步骤",
  "scenario-finished": "演示结束",
};
