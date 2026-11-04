import { useEffect, useState, type ReactNode } from "react";
import { MutationCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { acquireEvents } from "@/api/events";
import { ApiFailure } from "@/api/http";
import { sessionKey } from "@/features/auth/session";
import type { SessionResponse } from "@/types/api";

export function makeQueryClient() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
    mutationCache: new MutationCache({
      onError: (error) => {
        if (error instanceof ApiFailure && error.code === "UNAUTHORIZED") {
          client.setQueryData<SessionResponse>(sessionKey, (old) => ({
            authenticated: false,
            adminConfigured: old?.adminConfigured ?? true,
            expiresAt: null,
          }));
          void client.invalidateQueries({ queryKey: sessionKey });
        }
      },
    }),
  });
  return client;
}

export function AppProviders({ children }: { children: ReactNode }) {
  const [client] = useState(makeQueryClient);
  useEffect(() => {
    document.documentElement.classList.add("dark");
    return acquireEvents();
  }, []);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
