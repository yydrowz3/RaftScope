import i18n from "@/i18n";
import { I18nextProvider, useTranslation } from "react-i18next";
import { useEffect, useState, type ReactNode } from "react";
import { MutationCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "./theme";
import { Startup, useServerStartup } from "@/features/connection/startup";
import { ApiFailure } from "@/api/http";
import { sessionKey } from "@/features/auth/session";
import type { SessionResponse } from "@/types/api";

function makeQueryClient() {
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

function DocumentLanguage() {
  const { t, i18n } = useTranslation();
  useEffect(() => {
    document.documentElement.lang = i18n.language;
    document.title = "RaftScope";
    document
      .querySelector('meta[name="description"]')
      ?.setAttribute(
        "content",
        t(
          "Observe Raft elections, log replication and a versioned KV state machine in a shared live console.",
        ),
      );
  }, [t, i18n.language]);
  return null;
}

export function AppProviders({ children }: { children: ReactNode }) {
  const [client] = useState(makeQueryClient);
  const startup = useServerStartup();
  return (
    <I18nextProvider i18n={i18n}>
      <DocumentLanguage />
      <ThemeProvider>
        <QueryClientProvider client={client}>
          <Startup.Provider value={startup}>{children}</Startup.Provider>
        </QueryClientProvider>
      </ThemeProvider>
    </I18nextProvider>
  );
}
