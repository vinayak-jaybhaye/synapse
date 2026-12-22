import { logError } from "@/lib/logging";
import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/**
 * Merge Tailwind classes with conflict resolution.
 */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

/**
 * Convert a numeric role color to a hex string.
 * Returns a neutral gray when no color is set.
 */
export function getRoleColorHex(color?: number): string {
  if (!color) return "#94a3b8";
  return "#" + color.toString(16).padStart(6, "0");
}

/**
 * Extract initials from a name string.
 * @param name - The name to extract initials from
 * @param length - Number of characters (default: 2)
 */
export function getInitials(name: string, length = 2): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  return (
    words.length > 1
      ? words
          .slice(0, length)
          .map((word) => Array.from(word)[0])
          .join("")
      : Array.from(words[0] || "?")
          .slice(0, length)
          .join("")
  ).toUpperCase();
}

/**
 * Format an ISO timestamp into a short time string (e.g. "2:30 PM").
 */
export function formatTimestamp(iso: string): string {
  return new Date(iso).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
  });
}

/**
 * Format an ISO timestamp into a relative or absolute date string.
 */
export function formatDate(iso: string): string {
  const date = new Date(iso);
  const now = new Date();
  const diff = now.getTime() - date.getTime();
  const days = Math.floor(diff / (1000 * 60 * 60 * 24));

  if (days === 0) return "Today";
  if (days === 1) return "Yesterday";
  if (days < 7) return date.toLocaleDateString([], { weekday: "long" });
  return date.toLocaleDateString([], {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

/**
 * Safely copy text to clipboard with fallback for non-secure HTTP contexts.
 */
export async function copyToClipboard(text: string): Promise<boolean> {
  if (typeof window === "undefined") return false;
  if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fallback below
    }
  }
  try {
    const textArea = document.createElement("textarea");
    textArea.value = text;
    textArea.style.position = "fixed";
    textArea.style.left = "-999999px";
    textArea.style.top = "-999999px";
    document.body.appendChild(textArea);
    textArea.focus();
    textArea.select();
    const successful = document.execCommand("copy");
    document.body.removeChild(textArea);
    return successful;
  } catch (err) {
    logError("Fallback copy failed", err);
    return false;
  }
}
