import { useTranslation } from "react-i18next";
import { useCluster } from "@/stores/cluster";
import { useSession } from "./session";
export function useAccess() {
  const { t } = useTranslation();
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
      ? t("Read-only mode: administrative operations require an administrator.")
      : !live
        ? t("Operations resume when the live connection recovers; displayed data may be stale.")
        : busy
          ? t(
              "An experiment is running or recovering. Manual controls are paused; the cluster can still be reset.",
            )
          : t("Operations affect all visitors; server state determines the result."),
  };
}
