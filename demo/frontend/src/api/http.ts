import type { ApiError, ErrorCode } from "@/types/api";

export class ApiFailure extends Error {
  readonly code: ErrorCode | "NETWORK_ERROR";
  readonly status: number;
  constructor(error: ApiError | { code: "NETWORK_ERROR"; message: string }, status = 0) {
    super(error.message);
    this.name = "ApiFailure";
    this.code = error.code;
    this.status = status;
  }
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      ...init,
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...init?.headers },
    });
  } catch (error) {
    if (error instanceof Error && error.name === "AbortError") throw error;
    throw new ApiFailure({ code: "NETWORK_ERROR", message: "连接中断，请检查网络后重试" });
  }
  if (!response.ok) {
    let error: ApiError;
    try {
      error = await response.json();
    } catch {
      throw new ApiFailure(
        { code: "NETWORK_ERROR", message: `服务暂不可用（${response.status}）` },
        response.status,
      );
    }
    throw new ApiFailure(error, response.status);
  }
  try {
    return (await response.json()) as T;
  } catch (error) {
    if (error instanceof Error && error.name === "AbortError") throw error;
    throw new ApiFailure({
      code: "NETWORK_ERROR",
      message: "响应未能完整读取，请重新核对服务端结果",
    });
  }
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "请求未完成，请稍后重试";
}
