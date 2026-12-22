"use client";

import { logError } from "@/lib/logging";
import React, { useState, useEffect, useRef, useCallback } from "react";
import { useUIStore } from "../../store/ui-store";
import { Paperclip, Smile, Send } from "lucide-react";
import EmojiPickerPopover from "./EmojiPickerPopover";
import MentionPickerPopover from "./MentionPickerPopover";
import UploadAttachmentItem from "./UploadAttachmentItem";
import DeliveryStatus from "./DeliveryStatus";
import { useMessageDelivery } from "./useMessageDelivery";
import { OutboxItem, useOutbox } from "../../store/outbox-store";
import { useDraftStore, emptyDraft } from "../../store/draft-store";
import { editMentions, encodeMentions } from "../../lib/draft-mentions";
import { PendingUploadState, Member } from "../../types";
import { useChannelPermissions } from "../../hooks/usePermissions";
import { mediaApi } from "../../services/api/media";
import { getAccountSignal, normalizeError } from "../../lib/api";
import { gateway } from "../../features/realtime/gateway";

// Local keys only. LAN previews over HTTP may lack crypto.randomUUID.
let nextLocalId = 0;

interface MessageComposerProps {
  channelId: string;
  placeholder: string;
  onSent: () => void;
  draftKey: string;
  permissions?: string;
  isDM?: boolean;
  guildId?: string;
}

export default function MessageComposer({
  channelId,
  placeholder,
  onSent,
  draftKey,
  permissions,
  isDM,
  guildId,
}: MessageComposerProps) {
  const draft = useDraftStore((state) => state.drafts[draftKey] ?? emptyDraft);
  const { text: inputText, mentions, reply: replyTarget, uploads: pendingUploads } = draft;
  const update = useDraftStore((state) => state.update);
  const setPendingUploads = useCallback(
    (change: (uploads: PendingUploadState[]) => PendingUploadState[]) => {
      useDraftStore.getState().updateUploads(draftKey, change);
    },
    [draftKey],
  );
  const { deliver, resolveChannel } = useMessageDelivery(channelId, onSent);
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [mentionQuery, setMentionQuery] = useState("");
  const mentionTriggerIndexRef = useRef<number>(-1);

  const { canSendMessages } = useChannelPermissions(permissions, isDM);

  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const highlightRef = useRef<HTMLDivElement>(null);
  const emojiButtonRef = useRef<HTMLButtonElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const adjustTextareaHeight = useCallback(() => {
    if (textareaRef.current) {
      textareaRef.current.style.height = "auto";
      const newHeight = Math.min(textareaRef.current.scrollHeight, 250);
      textareaRef.current.style.height = `${newHeight}px`;
      // Sync highlight overlay height
      if (highlightRef.current) {
        highlightRef.current.style.height = `${newHeight}px`;
      }
    }
  }, []);

  // Auto focus the input field on channel load
  useEffect(() => {
    setTimeout(() => {
      if (textareaRef.current) {
        textareaRef.current.focus();
        adjustTextareaHeight();
      }
    }, 50);
  }, [draftKey, adjustTextareaHeight]);

  const syncHighlightScroll = () => {
    if (textareaRef.current && highlightRef.current) {
      highlightRef.current.scrollTop = textareaRef.current.scrollTop;
      highlightRef.current.scrollLeft = textareaRef.current.scrollLeft;
    }
  };

  const lastTypingRef = useRef<number>(0);

  const handleTextChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const val = e.target.value;
    update(draftKey, {
      text: val,
      mentions: editMentions(inputText, mentions, val, e.target.selectionStart),
    });
    adjustTextareaHeight();

    const now = Date.now();
    if (val.length > 0 && now - lastTypingRef.current > 2000) {
      lastTypingRef.current = now;
      gateway.sendTypingStart(channelId);
    }

    // Mention detection: look for @ trigger
    if (guildId && !isDM) {
      const cursorPos = e.target.selectionStart;
      const textUpToCursor = val.slice(0, cursorPos);
      // Find the last @ that isn't inside an existing <@id> tag
      const lastAtIndex = textUpToCursor.lastIndexOf("@");
      if (lastAtIndex >= 0) {
        // Make sure this @ is either at position 0 or preceded by a space/newline
        const charBefore = lastAtIndex > 0 ? textUpToCursor[lastAtIndex - 1] : " ";
        if (charBefore === " " || charBefore === "\n" || lastAtIndex === 0) {
          const query = textUpToCursor.slice(lastAtIndex + 1);
          // Only open if query doesn't contain spaces (still typing the name)
          if (!query.includes(" ") && query.length <= 32) {
            setMentionOpen(true);
            setMentionQuery(query);
            mentionTriggerIndexRef.current = lastAtIndex;
            return;
          }
        }
      }
      setMentionOpen(false);
      setMentionQuery("");
    }
  };

  const handleMentionSelect = useCallback(
    (member: Member) => {
      const textarea = textareaRef.current;
      if (!textarea) return;

      const triggerIndex = mentionTriggerIndexRef.current;
      const cursorPos = textarea.selectionStart;
      const before = inputText.slice(0, triggerIndex);
      const after = inputText.slice(cursorPos);
      const displayName = member.nickname || member.display_name || member.username;
      const mentionDisplay = `@${displayName} `;
      const newText = before + mentionDisplay + after;

      update(draftKey, {
        text: newText,
        mentions: editMentions(
          inputText,
          mentions,
          newText,
          before.length + mentionDisplay.length,
          {
            start: before.length,
            end: before.length + mentionDisplay.length - 1,
            userId: member.user_id,
          },
        ),
      });
      setMentionOpen(false);
      setMentionQuery("");

      setTimeout(() => {
        textarea.focus();
        const newCursorPos = before.length + mentionDisplay.length;
        textarea.setSelectionRange(newCursorPos, newCursorPos);
        adjustTextareaHeight();
      }, 0);
    },
    [inputText, mentions, draftKey, update, adjustTextareaHeight],
  );

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    // Don't handle Enter/Tab/Arrow when mention picker is open — it handles them via capture
    if (mentionOpen && ["ArrowUp", "ArrowDown", "Enter", "Tab", "Escape"].includes(e.key)) {
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSubmit(e as unknown as React.FormEvent);
    }
  };

  const canSend =
    canSendMessages &&
    (inputText.trim().length > 0 || pendingUploads.length > 0) &&
    pendingUploads.every((upload) => upload.state === "UPLOADED" && upload.uploadId);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSend) return;

    void deliver({
      ...draft,
      id: String(++nextLocalId),
      destination: draftKey,
      content: encodeMentions(inputText, mentions),
    });
    update(draftKey, emptyDraft);
    if (textareaRef.current) textareaRef.current.style.height = "auto";
  };

  const editFailed = (item: OutboxItem) => {
    useOutbox.getState().remove(item.id);
    const { text, mentions, uploads, reply } = item;
    update(draftKey, { text, mentions, uploads, reply });
    textareaRef.current?.focus();
    requestAnimationFrame(adjustTextareaHeight);
  };

  const handleEmojiSelect = (emoji: { native: string }) => {
    const textarea = textareaRef.current;
    if (!textarea) return;

    const start = textarea.selectionStart;
    const end = textarea.selectionEnd;
    const currentText = inputText;

    const newText = currentText.substring(0, start) + emoji.native + currentText.substring(end);

    update(draftKey, {
      text: newText,
      mentions: editMentions(inputText, mentions, newText, start + emoji.native.length),
    });

    setTimeout(() => {
      textarea.focus();
      textarea.setSelectionRange(start + emoji.native.length, start + emoji.native.length);
      adjustTextareaHeight();
    }, 0);
  };

  // ─── Drag & Drop & Upload Logic ──────────────────────────────────────────

  const startUpload = useCallback(
    async (uploadState: PendingUploadState) => {
      const signal = getAccountSignal();
      const ownsUpload = () =>
        !signal.aborted &&
        useDraftStore
          .getState()
          .drafts[draftKey]?.uploads.some((upload) => upload.id === uploadState.id);
      const MB = 1024 * 1024;
      const MAX_SIZE = 25 * MB;

      // Client-side size validation — not an unexpected error, so handle before try/catch
      if (uploadState.file.size > MAX_SIZE) {
        const errorMessage = `File is too large (max 25MB)`;
        setPendingUploads((prev) =>
          prev.map((u) => (u.id === uploadState.id ? { ...u, state: "FAILED", errorMessage } : u)),
        );
        useUIStore.getState().showToast(errorMessage, "error");
        return;
      }

      try {
        // 1. Generate Upload URL
        const extMatch = uploadState.file.name.match(/(\.[^.]+)$/);
        const extension = extMatch ? extMatch[1] : "";

        setPendingUploads((prev) =>
          prev.map((u) => (u.id === uploadState.id ? { ...u, state: "UPLOADING" } : u)),
        );

        const uploadChannel = await resolveChannel();
        if (!ownsUpload()) return;
        const { upload_url, upload_id } = await mediaApi.generateAttachmentUploadUrl(
          uploadChannel,
          {
            category: "attachment",
            extension,
            file_name: uploadState.file.name,
            size: uploadState.file.size,
            content_type: uploadState.file.type || "application/octet-stream",
          },
        );
        if (signal.aborted) return;
        if (!ownsUpload()) {
          await mediaApi.cancelUpload(upload_id);
          return;
        }

        setPendingUploads((prev) =>
          prev.map((u) => (u.id === uploadState.id ? { ...u, uploadId: upload_id } : u)),
        );

        // 2. Put file to S3
        await mediaApi.uploadFileToS3(upload_url, uploadState.file, (progressEvent) => {
          if (ownsUpload() && progressEvent.total) {
            const progress = (progressEvent.loaded * 100) / progressEvent.total;
            setPendingUploads((prev) =>
              prev.map((u) => (u.id === uploadState.id ? { ...u, progress } : u)),
            );
          }
        });
        if (!ownsUpload()) return;

        // 3. Mark Complete
        await mediaApi.markUploadComplete(upload_id);
        if (!ownsUpload()) return;

        setPendingUploads((prev) =>
          prev.map((u) =>
            u.id === uploadState.id ? { ...u, state: "UPLOADED", progress: 100 } : u,
          ),
        );
      } catch (error: unknown) {
        if (!ownsUpload()) return;
        const errorMessage = normalizeError(error).message;
        setPendingUploads((prev) =>
          prev.map((u) => (u.id === uploadState.id ? { ...u, state: "FAILED", errorMessage } : u)),
        );
      }
    },
    [resolveChannel, draftKey, setPendingUploads],
  );

  const processFiles = useCallback(
    (files: FileList | File[]) => {
      if (pendingUploads.length + files.length > 10) {
        useUIStore.getState().showToast("A message can have up to 10 attachments.", "error");
        return;
      }
      const newUploads: PendingUploadState[] = Array.from(files).map((file) => {
        const isImage = file.type.startsWith("image/");
        const isVideo = file.type.startsWith("video/");
        return {
          id: String(++nextLocalId),
          file,
          state: "QUEUED",
          progress: 0,
          previewUrl: isImage || isVideo ? URL.createObjectURL(file) : undefined,
        };
      });

      setPendingUploads((prev) => [...prev, ...newUploads]);
      newUploads.forEach(startUpload);
    },
    [pendingUploads.length, startUpload, setPendingUploads],
  );

  const handleFileSelect = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files && e.target.files.length > 0) {
      processFiles(e.target.files);
    }
    // Reset input so the same file can be selected again if needed
    if (fileInputRef.current) {
      fileInputRef.current.value = "";
    }
  };

  const removeUpload = async (id: string) => {
    const upload = pendingUploads.find((u) => u.id === id);
    if (!upload) return;

    setPendingUploads((prev) => prev.filter((u) => u.id !== id));

    if (upload.previewUrl) {
      URL.revokeObjectURL(upload.previewUrl);
    }

    if (upload.uploadId) {
      try {
        await mediaApi.cancelUpload(upload.uploadId);
      } catch (e) {
        logError("Failed to cancel upload on backend", e);
      }
    }
  };

  const retryUpload = (id: string) => {
    const upload = pendingUploads.find((u) => u.id === id);
    if (!upload) return;
    startUpload(upload);
  };

  // Drag overlay handlers
  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (!isDragging) setIsDragging(true);
  };

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(false);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(false);

    if (e.dataTransfer.files && e.dataTransfer.files.length > 0) {
      processFiles(e.dataTransfer.files);
    }
  };

  return (
    <div
      className={`relative bg-bg-elevated border rounded-xl transition-colors ${
        isDragging
          ? "border-accent-border bg-accent/10"
          : "border-control-edge focus-within:border-accent-border"
      }`}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      <DeliveryStatus
        destination={draftKey}
        canSend={canSendMessages}
        canEdit={!inputText && !pendingUploads.length && !replyTarget}
        onRetry={deliver}
        onEdit={editFailed}
      />
      {/* Attachments Preview Area */}
      {pendingUploads.length > 0 && (
        <div className="flex overflow-x-auto gap-3 p-4 pb-0">
          {pendingUploads.map((upload) => (
            <UploadAttachmentItem
              key={upload.id}
              upload={upload}
              onRemove={removeUpload}
              onRetry={retryUpload}
            />
          ))}
        </div>
      )}

      {/* Input Bar */}
      <form onSubmit={handleSubmit} className="px-2.5 py-2 flex items-end gap-2 relative">
        <input
          type="file"
          multiple
          className="hidden"
          ref={fileInputRef}
          onChange={handleFileSelect}
        />

        <div className="relative flex items-center mb-0.5">
          <button
            ref={emojiButtonRef}
            type="button"
            className={`ui-icon-button size-9 ${
              showEmojiPicker
                ? "text-accent-text bg-bg-tertiary"
                : "text-text-secondary hover:text-text-primary"
            }`}
            title="Emoji picker"
            aria-label="Emoji picker"
            aria-expanded={showEmojiPicker}
            onClick={() => setShowEmojiPicker((prev) => !prev)}
          >
            <Smile className="size-5" />
          </button>

          <EmojiPickerPopover
            open={showEmojiPicker}
            onClose={() => {
              setShowEmojiPicker(false);
              textareaRef.current?.focus();
            }}
            onEmojiSelect={handleEmojiSelect}
            anchorRef={emojiButtonRef}
          />
        </div>

        <div className="min-w-0 flex-1 relative">
          <MentionPickerPopover
            open={mentionOpen}
            query={mentionQuery}
            guildId={guildId}
            onSelect={handleMentionSelect}
            onClose={() => {
              setMentionOpen(false);
              setMentionQuery("");
            }}
            anchorRef={textareaRef}
          />
          {/* Highlight overlay — mirrors textarea content with styled mentions */}
          {mentions.length > 0 && (
            <div
              ref={highlightRef}
              aria-hidden="true"
              className="absolute inset-0 pointer-events-none ui-reading composer-reading py-1.5 min-h-[36px] whitespace-pre-wrap break-words overflow-hidden no-scrollbar text-transparent"
            >
              {mentions.map(({ start, end, userId }, index) => (
                <React.Fragment key={`${start}-${userId}`}>
                  {inputText.slice(mentions[index - 1]?.end ?? 0, start)}
                  <span className="bg-accent/20 rounded">{inputText.slice(start, end)}</span>
                </React.Fragment>
              ))}
              {inputText.slice(mentions[mentions.length - 1].end)}
            </div>
          )}
          <textarea
            ref={textareaRef}
            disabled={!canSendMessages}
            value={inputText}
            onChange={handleTextChange}
            onKeyDown={handleKeyDown}
            onScroll={syncHighlightScroll}
            placeholder={
              canSendMessages
                ? placeholder
                : "You do not have permission to send messages in this channel."
            }
            aria-label={placeholder}
            rows={1}
            className="w-full bg-transparent border-none outline-none focus:outline-none focus:ring-0 focus-visible:outline-none ui-reading composer-reading enabled:placeholder:truncate placeholder:text-text-muted resize-none max-h-[250px] py-1.5 min-h-[36px] no-scrollbar relative z-[1] text-text-primary caret-text-primary"
          />
        </div>

        <div className="flex items-center gap-1.5 mb-0.5 relative">
          <button
            type="button"
            className="text-text-secondary hover:text-text-primary ui-icon-button size-9"
            title="Upload attachments"
            aria-label="Upload attachments"
            onClick={() => fileInputRef.current?.click()}
          >
            <Paperclip className="size-5" />
          </button>

          <button
            type="submit"
            disabled={!canSend}
            className={`size-9 ml-0.5 rounded-lg flex items-center justify-center transition-colors ${
              canSend
                ? "bg-accent hover:bg-accent-hover text-accent-foreground"
                : "text-text-muted bg-surface-hover"
            }`}
            title="Send Message"
            aria-label="Send Message"
          >
            <Send className="h-4 w-4 ml-0.5" />
          </button>
        </div>
      </form>
    </div>
  );
}
