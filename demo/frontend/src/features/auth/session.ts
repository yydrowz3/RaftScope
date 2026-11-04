import { useQuery } from "@tanstack/react-query";
import { request } from "@/api/http";
import type { SessionResponse } from "@/types/api";

export const sessionKey = ["admin-session"] as const;
export const sessionOptions = {
  queryKey: sessionKey,
  queryFn: ({ signal }: { signal: AbortSignal }) =>
    request<SessionResponse>("/auth/session", { signal }),
  staleTime: 30_000,
  retry: false,
};
export function useSession() {
  return useQuery(sessionOptions);
}
