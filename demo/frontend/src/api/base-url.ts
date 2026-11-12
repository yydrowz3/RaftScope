// Shared by Vite's startup validation and the browser API client.
export function parseApiBaseURL(value: string | undefined): string {
  const message =
    "VITE_API_BASE_URL must be empty for same-origin requests or an http(s) backend origin without /api, a path, credentials, query or fragment (e.g. http://localhost:8080).";
  if (!value?.trim()) return "";
  const origin = value.trim().replace(/\/+$/, "");
  let url: URL;
  try {
    url = new URL(origin);
  } catch {
    throw new Error(message);
  }
  if (
    !/^https?:\/\/[^/?#\\@\s]+$/i.test(origin) ||
    !["http:", "https:"].includes(url.protocol) ||
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash
  ) {
    throw new Error(message);
  }
  return url.origin;
}
