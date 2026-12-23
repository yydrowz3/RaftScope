import { parseApiBaseURL } from "./base-url";

const baseURL = parseApiBaseURL(import.meta.env.VITE_API_BASE_URL);
export const healthURL = `${baseURL}/healthz`;

export function apiURL(path: string): string {
  return `${baseURL}/api${path}`;
}
