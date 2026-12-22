"use client";

import React, { useState, useEffect, useRef } from "react";
import { useAuthStore } from "../../store/auth-store";
import { Message } from "../../types";
import { formatTimestamp } from "../../lib/utils";
import Avatar from "../ui/Avatar";
import { normalizeError } from "../../lib/api";
import { useUIStore } from "../../store/ui-store";
import { useMessageRegistry } from "../../store/message-registry";

import MessageContent from "./MessageContent";
import MessageActions from "./MessageActions";
import MessageReactions from "./MessageReactions";
import MessageEditForm from "./MessageEditForm";
import MessageReplyPreview from "./MessageReplyPreview";
import UserProfilePopover from "../../features/profile/components/UserProfilePopover";

interface MessageItemProps {
  msg: Message;
  onReply: () => void;
  onEdit: (messageId: string, content: string) => Promise<void>;
  onDelete: (messageId: string) => Promise<void>;
  onAddReaction: (messageId: string, emoji: string) => Promise<void>;
  onRemoveReaction: (messageId: string, emoji: string) => Promise<void>;
  canManageMessages?: boolean;
  canAddReactions?: boolean;
  grouped?: boolean;
}

export default React.memo(function MessageItem({
  msg,
  onReply,
  onEdit,
  onDelete,
  onAddReaction,
  onRemoveReaction,
  canManageMessages = false,
  canAddReactions = true,
  grouped = false,
}: MessageItemProps) {
  const { user } = useAuthStore();
  const [isEditing, setIsEditing] = useState(false);
  const { register, unregister, highlightedMessageId } = useMessageRegistry();
  const itemRef = useRef<HTMLDivElement>(null);

  // Register DOM node for jump-to-message
  useEffect(() => {
    if (itemRef.current) {
      register(msg.id, itemRef.current);
    }
    return () => {
      unregister(msg.id);
    };
  }, [msg.id, register, unregister]);

  const isAuthor = msg.author.id === user?.id || msg.author_id === user?.id;
  const name = msg.author.display_name || msg.author.username || "Unknown member";
  const timestamp = formatTimestamp(msg.created_at);
  const isHighlighted = highlightedMessageId === msg.id;

  const handleEditSubmit = async (content: string) => {
    try {
      await onEdit(msg.id, content);
      setIsEditing(false);
    } catch (err) {
      useUIStore.getState().showToast(normalizeError(err).message, "error");
    }
  };

  return (
    <div
      ref={itemRef}
      data-grouped={grouped}
      className={`message-row flex gap-3 group hover:bg-surface-hover -mx-2 px-2 rounded-lg transition-colors relative pointer-coarse:pr-10 ${isHighlighted ? "animate-message-highlight" : ""}`}
    >
      {grouped ? (
        <div className="flex w-10 shrink-0 items-start justify-center pt-1 text-xxs tabular-nums text-text-muted">
          <time
            aria-hidden="true"
            title={timestamp}
            dateTime={msg.created_at}
            className="opacity-0 group-hover:opacity-100 group-focus-within:opacity-100"
          >
            {new Date(msg.created_at).toLocaleTimeString([], {
              hour: "2-digit",
              minute: "2-digit",
              hourCycle: "h23",
            })}
          </time>
        </div>
      ) : (
        <UserProfilePopover userId={msg.author_id} side="right" align="start">
          <button
            type="button"
            className="shrink-0 self-start rounded-full"
            aria-label={`View ${name}'s profile`}
          >
            <Avatar id={msg.author_id} name={name} mediaKey={msg.author?.avatar_key} />
          </button>
        </UserProfilePopover>
      )}

      {/* Message Details */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Reply Preview */}
        {msg.reply_preview && <MessageReplyPreview replyPreview={msg.reply_preview} />}

        {!grouped && (
          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 leading-5">
            <UserProfilePopover userId={msg.author_id} side="right" align="start">
              <button
                type="button"
                className="max-w-full truncate text-sm font-semibold text-text-primary hover:underline"
                title={name}
              >
                {name}
              </button>
            </UserProfilePopover>
            <time
              dateTime={msg.created_at}
              title={new Date(msg.created_at).toLocaleString()}
              className="text-xs text-text-muted tabular-nums"
            >
              {timestamp}
            </time>
            {msg.edited_at && !msg.deleted && (
              <span className="text-xxs text-text-muted">(edited)</span>
            )}
          </div>
        )}
        {grouped && (
          <span className="sr-only">
            {name} at {timestamp}
          </span>
        )}

        {/* Dynamic Body: Edit Form vs Rendered Content */}
        {isEditing ? (
          <MessageEditForm
            initialContent={msg.content}
            onSubmit={handleEditSubmit}
            onCancel={() => setIsEditing(false)}
          />
        ) : (
          <MessageContent msg={msg} grouped={grouped} />
        )}

        {/* Reactions List */}
        {!msg.deleted && (
          <MessageReactions
            messageId={msg.id}
            reactions={msg.reactions || []}
            onAddReaction={onAddReaction}
            onRemoveReaction={onRemoveReaction}
            canAddReactions={canAddReactions}
          />
        )}
      </div>

      {/* Hover Action Toolbar */}
      {!msg.deleted && !isEditing && (
        <MessageActions
          messageId={msg.id}
          isAuthor={isAuthor}
          canManageMessages={canManageMessages}
          canAddReactions={canAddReactions}
          onReply={onReply}
          onEdit={() => setIsEditing(true)}
          onDelete={onDelete}
          onAddReaction={onAddReaction}
        />
      )}
    </div>
  );
});
