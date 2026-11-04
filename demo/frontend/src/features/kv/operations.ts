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
        message:
          "The write response was not confirmed; the operation may have executed. Read again to verify before retrying the write.",
      });
    if (error instanceof Error && (error.name === "AbortError" || error.name === "TimeoutError"))
      throw new ApiFailure({ code: "TIMEOUT", message: "Read timed out. Please try again later." });
    throw error;
  }
}
export const resultLabels: Record<string, string> = {
  WRONG_LEADER: "Wrong Leader",
  NO_KEY: "Key not found",
  VERSION_CONFLICT: "Version conflict",
  WRITE_UNKNOWN: "Write outcome unknown",
  TIMEOUT: "Request timed out",
  RATE_LIMITED: "Rate limited",
  CAPACITY_EXCEEDED: "Capacity exceeded",
  UNAUTHORIZED: "Session expired",
  SCENARIO_BUSY: "Experiment in progress",
  INVALID_ARGUMENT: "Invalid input",
  ADMIN_UNAVAILABLE: "Administrator not configured",
  NETWORK_ERROR: "Connection lost",
};
