import { create } from "zustand";
import type { Message, PendingUploadState } from "../types";
import type { Mention } from "../lib/draft-mentions";

export interface Draft {
  text: string;
  mentions: Mention[];
  reply: Message | null;
  uploads: PendingUploadState[];
}

export const emptyDraft: Draft = { text: "", mentions: [], reply: null, uploads: [] };

interface DraftStore {
  drafts: Record<string, Draft>;
  update: (key: string, patch: Partial<Draft>) => void;
  updateUploads: (
    key: string,
    change: (uploads: PendingUploadState[]) => PendingUploadState[],
  ) => void;
  clear: () => void;
}

// One in-memory store per active account. Navigation unmounts the editor,
// while the draft and any ongoing transfers keep their original destination.
export const useDraftStore = create<DraftStore>((set, get) => ({
  drafts: {},
  update(key, patch) {
    const drafts = { ...get().drafts };
    const next = { ...(drafts[key] ?? emptyDraft), ...patch };
    if (next.text || next.reply || next.uploads.length) drafts[key] = next;
    else delete drafts[key];
    set({ drafts });
  },
  updateUploads(key, change) {
    const { drafts, update } = get();
    update(key, { uploads: change(drafts[key]?.uploads ?? []) });
  },
  clear() {
    for (const draft of Object.values(get().drafts)) {
      for (const upload of draft.uploads) {
        if (upload.previewUrl) URL.revokeObjectURL(upload.previewUrl);
      }
    }
    set({ drafts: {} });
  },
}));
