import { create } from "zustand";
import type { Draft } from "./draft-store";

export interface Submission extends Draft {
  id: string;
  destination: string;
  content: string;
}

export interface OutboxItem extends Submission {
  failure?: { uncertain: boolean; reason: string };
}

export function releasePreviews(item: Submission) {
  for (const upload of item.uploads) {
    if (upload.previewUrl) URL.revokeObjectURL(upload.previewUrl);
  }
}

// Keep unacknowledged messages through navigation, but never persist files or
// text to storage. Only the current attempt owns its previews.
export const useOutbox = create<{
  items: OutboxItem[];
  start: (item: Submission) => boolean;
  fail: (id: string, failure: NonNullable<OutboxItem["failure"]>) => void;
  remove: (id: string) => void;
  clear: () => void;
}>((set, get) => ({
  items: [],
  start(item) {
    const existing = get().items.find((entry) => entry.id === item.id);
    if (existing && !existing.failure) return false;
    set({
      items: [
        ...get().items.filter((entry) => entry.id !== item.id),
        { ...item, failure: undefined },
      ],
    });
    return true;
  },
  fail(id, failure) {
    set(({ items }) => ({
      items: items.map((entry) => (entry.id === id ? { ...entry, failure } : entry)),
    }));
  },
  remove(id) {
    set(({ items }) => ({ items: items.filter((entry) => entry.id !== id) }));
  },
  clear() {
    get().items.forEach(releasePreviews);
    set({ items: [] });
  },
}));
