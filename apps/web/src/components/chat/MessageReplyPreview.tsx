"use client";

import { Reply } from "lucide-react";
import type { Message } from "../../types";
import { useMessageRegistry } from "../../store/message-registry";

interface MessageReplyPreviewProps {
  replyPreview: NonNullable<Message["reply_preview"]>;
}

export default function MessageReplyPreview({ replyPreview }: MessageReplyPreviewProps) {
  const scrollToMessage = useMessageRegistry((state) => state.scrollToMessage);
  const name = replyPreview.username || "Unknown member";
  const excerpt = replyPreview.content || "Attachment";

  return (
    <div className="mb-1 flex min-w-0 items-center gap-1.5 text-xs text-text-muted">
      <Reply className="size-3.5 shrink-0" aria-hidden="true" />
      {replyPreview.deleted ? (
        <span className="italic">Original message was deleted.</span>
      ) : (
        <button
          type="button"
          onClick={() => scrollToMessage(replyPreview.id)}
          className="flex min-w-0 items-baseline gap-1.5 rounded-sm text-left hover:text-text-primary"
          aria-label={`Jump to message by ${name}: ${excerpt}`}
        >
          <span className="max-w-[45%] shrink-0 truncate font-semibold text-text-secondary">
            {name}
          </span>
          <span className="truncate">{excerpt}</span>
        </button>
      )}
    </div>
  );
}
