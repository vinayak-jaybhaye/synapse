export function getMediaUrl(key?: string | null): string | undefined {
  if (!key) return undefined;
  if (key.startsWith("http")) return key;
  let s3Url = process.env.NEXT_PUBLIC_S3_URL || "http://localhost:4566/synapse-bucket";
  if (
    typeof window !== "undefined" &&
    window.location.hostname !== "localhost" &&
    window.location.hostname !== "127.0.0.1"
  ) {
    s3Url = s3Url
      .replace("localhost", window.location.hostname)
      .replace("127.0.0.1", window.location.hostname);
    if (window.location.protocol === "https:") {
      s3Url = s3Url.replace("http://", "https://");
    }
  }
  return `${s3Url}/${key}`;
}
