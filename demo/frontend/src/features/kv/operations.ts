import { ApiFailure, request } from "@/api/http";
import type { KVResponse, Operation, PutRequest } from "@/types/api";
export type KVInput = PutRequest & { operation: Operation };
export async function executeKV(
  input: KVInput,
  signal: AbortSignal,
): Promise<KVResponse & { operation: Operation }> {
  try {
    const result = await request<KVResponse>(
      input.operation === "get" ? `/kv?${new URLSearchParams({ key: input.key })}` : "/kv",
      input.operation === "get"
        ? { signal }
        : {
            method: "PUT",
            body: JSON.stringify({ key: input.key, value: input.value, version: input.version }),
            signal,
          },
    );
    return { ...result, operation: input.operation };
  } catch (error) {
    if (
      input.operation === "put" &&
      ((error instanceof ApiFailure && error.code === "NETWORK_ERROR") ||
        (error instanceof Error && (error.name === "AbortError" || error.name === "TimeoutError")))
    )
      throw new ApiFailure({
        code: "WRITE_UNKNOWN",
        message: "写入响应未能确认，操作可能已执行。请重新读取核对，不要直接重复写入。",
      });
    if (error instanceof Error && (error.name === "AbortError" || error.name === "TimeoutError"))
      throw new ApiFailure({ code: "TIMEOUT", message: "读取超时，请稍后重试" });
    throw error;
  }
}
export const resultLabels: Record<string, string> = {
  NO_KEY: "键不存在",
  VERSION_CONFLICT: "版本冲突",
  WRITE_UNKNOWN: "写入结果未知",
  TIMEOUT: "请求超时",
  RATE_LIMITED: "请求限速",
  CAPACITY_EXCEEDED: "容量不足",
  UNAUTHORIZED: "会话已失效",
  SCENARIO_BUSY: "演示占用中",
  INVALID_ARGUMENT: "输入不合法",
  ADMIN_UNAVAILABLE: "管理员未配置",
  NETWORK_ERROR: "连接中断",
};
