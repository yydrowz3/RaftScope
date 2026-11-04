import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import en from "./en.json";
import zhCN from "./zh-CN.json";
import ja from "./ja.json";
import type { LocalizedMessage, ScenarioId, ScenarioStatus } from "@/types/api";

export const languageStorageKey = "raft-lab-language";
export const languages = ["en", "zh-CN", "ja"] as const;
export type Language = (typeof languages)[number];
export function readLanguage(): Language {
  try {
    const value = localStorage.getItem(languageStorageKey);
    if (languages.includes(value as Language)) return value as Language;
  } catch {
    /* Use the in-memory preference when storage is unavailable. */
  }
  return "en";
}
void i18n.use(initReactI18next).init({
  resources: { en: { translation: en }, "zh-CN": { translation: zhCN }, ja: { translation: ja } },
  lng: readLanguage(),
  fallbackLng: "en",
  supportedLngs: [...languages],
  keySeparator: false,
  nsSeparator: false,
  initAsync: false,
  interpolation: { escapeValue: false },
});
export function setLanguage(language: Language) {
  void i18n.changeLanguage(language);
  try {
    localStorage.setItem(languageStorageKey, language);
  } catch {
    /* In-memory fallback. */
  }
}
export const scenarioNames: Record<ScenarioId, string> = {
  "election-replication": "Election and replication",
  "leader-failover": "Leader failover",
  "network-partition": "Network partition",
  "snapshot-catchup": "Snapshot catch-up",
};
const statuses: Record<ScenarioStatus, string> = {
  idle: "Not started",
  running: "Running",
  cancelling: "Cancelling and recovering",
  completed: "Completed",
  failed: "Failed",
  cancelled: "Cancelled",
};
const events: Record<string, string> = {
  "role-changed": "Role changed",
  "log-appended": "Log appended",
  committed: "Majority commit",
  applied: "State machine applied",
  "snapshot-created": "Snapshot created",
  "snapshot-installed": "Snapshot installed",
};
export function localizedMessage(
  message: LocalizedMessage | undefined,
  fallback = "",
  t = i18n.t,
): string {
  if (!message || !i18n.exists(message.key)) return fallback;
  const params = { ...message.params };
  if (typeof params.scenarioId === "string")
    params.scenario = t(scenarioNames[params.scenarioId as ScenarioId] ?? params.scenarioId);
  if (typeof params.status === "string")
    params.status = t(statuses[params.status as ScenarioStatus] ?? params.status);
  if (typeof params.eventType === "string")
    params.event = t(events[params.eventType] ?? params.eventType);
  if (typeof params.role === "string")
    params.role =
      { leader: "Leader", follower: "Follower", candidate: "Candidate" }[params.role] ??
      params.role;
  if (typeof params.stepKey === "string") {
    const { stepKey, ...stepParams } = params;
    params.step = localizedMessage({ key: stepKey, params: stepParams }, stepKey, t);
  }
  return t(message.key, params);
}
export default i18n;
