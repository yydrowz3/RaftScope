import { useCluster } from "@/stores/cluster";
import { useSession } from "./session";
export function useAccess() {
  const { data } = useSession();
  const connection = useCluster((s) => s.connection);
  const busy = useCluster(
    (s) => s.state?.scenario.status === "running" || s.state?.scenario.status === "cancelling",
  );
  const authenticated = data?.authenticated === true;
  const live = connection === "live";
  return {
    authenticated,
    live,
    busy,
    canOperate: authenticated && live && !busy,
    canReset: authenticated && live,
    reason: !authenticated
      ? "只读模式：管理操作需要管理员身份。"
      : !live
        ? "实时连接恢复后可操作；当前展示可能已过期。"
        : busy
          ? "演示正在运行或清理，手动操作暂不可用；仍可重置集群。"
          : "操作影响所有访客；结果以服务端状态为准。",
  };
}
