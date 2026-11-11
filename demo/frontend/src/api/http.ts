import i18n from "@/i18n";
import type { ApiError, ErrorCode } from "@/types/api";
import { apiURL } from "./url";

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
    response = await fetch(apiURL(path), {
      ...init,
      credentials: "include",
      headers: { "Content-Type": "application/json", ...init?.headers },
    });
  } catch (error) {
    if (error instanceof Error && error.name === "AbortError") throw error;
    throw new ApiFailure({
      code: "NETWORK_ERROR",
      message: "Connection lost. Check your network and try again.",
    });
  }
  if (!response.ok) {
    let error: ApiError;
    try {
      error = await response.json();
    } catch {
      throw new ApiFailure(
        { code: "NETWORK_ERROR", message: "Service unavailable ({{status}})" },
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
      message: "The response was incomplete. Verify the result on the server.",
    });
  }
}

export function errorMessage(error: unknown, t = i18n.t): string {
  if (error instanceof ApiFailure) {
    if (i18n.exists(error.message)) return t(error.message, { status: error.status });
    if (i18n.exists(`errors.${error.code}`)) return t(`errors.${error.code}`);
  }
  if (error instanceof Error && i18n.exists(error.message)) return t(error.message);
  return t("Request incomplete. Please try again later.");
}
