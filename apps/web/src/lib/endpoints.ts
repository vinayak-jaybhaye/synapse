// Local API and gateway URLs must use the frontend's actual hostname so the
// browser sends the same host-only session cookie to both services.
export function browserEndpoint(endpoint: string): string {
  if (typeof window === "undefined") return endpoint;

  const url = new URL(endpoint, window.location.origin);
  if (url.hostname === "localhost" || url.hostname === "127.0.0.1") {
    url.hostname = window.location.hostname;
  }
  if (window.location.protocol === "https:") {
    if (url.protocol === "http:") url.protocol = "https:";
    if (url.protocol === "ws:") url.protocol = "wss:";
  }
  return url.toString();
}
