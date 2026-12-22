"use client";

import { useState, useRef } from "react";
import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { Reply, Smile, Pencil, Trash2, MoreHorizontal, Loader2 } from "lucide-react";
import { IconButton, Button } from "../ui/Button";
import Dialog from "../ui/Dialog";
import Notice from "../ui/Notice";
import { normalizeError } from "../../lib/api";
import EmojiPickerPopover from "./EmojiPickerPopover";

interface MessageActionsProps {
  messageId: string;
  isAuthor: boolean;
  onReply: () => void;
  onEdit: () => void;
  onDelete: (messageId: string) => Promise<void>;
  onAddReaction: (messageId: string, emoji: string) => Promise<void>;
  canManageMessages?: boolean;
  canAddReactions?: boolean;
}

export default function MessageActions({
  messageId,
  isAuthor,
  onReply,
  onEdit,
  onDelete,
  onAddReaction,
  canManageMessages = false,
  canAddReactions = true,
}: MessageActionsProps) {
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);
  const moveFocus = useRef(false);
  const [mobileAnchor, setMobileAnchor] = useState(false);
  const emojiButtonRef = useRef<HTMLButtonElement>(null);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const canDelete = isAuthor || canManageMessages;

  const deleteMessage = async () => {
    if (pending) return;
    setPending(true);
    setError("");
    try {
      await onDelete(messageId);
      setConfirmDelete(false);
    } catch (error) {
      setError(normalizeError(error).message);
    } finally {
      setPending(false);
    }
  };

  return (
    <>
      <div
        className="absolute right-1 -top-3 z-10 flex items-center rounded-lg border border-border-custom bg-bg-elevated p-0.5 shadow-md opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:hidden"
        role="toolbar"
        aria-label="Message actions"
      >
        <IconButton label="Reply" className="size-8" onClick={onReply}>
          <Reply className="size-4" />
        </IconButton>
        <button
          ref={emojiButtonRef}
          type="button"
          className="ui-icon-button size-8"
          disabled={!canAddReactions}
          aria-expanded={showEmojiPicker}
          title="Add reaction"
          aria-label="Add reaction"
          onClick={() => {
            setMobileAnchor(false);
            setShowEmojiPicker(!showEmojiPicker);
          }}
        >
          <Smile className="size-4" />
        </button>
        {isAuthor && (
          <IconButton label="Edit message" className="size-8" onClick={onEdit}>
            <Pencil className="size-4" />
          </IconButton>
        )}
        {canDelete && (
          <IconButton
            label="Delete message"
            className="size-8 text-destructive hover:text-destructive"
            onClick={() => setConfirmDelete(true)}
          >
            <Trash2 className="size-4" />
          </IconButton>
        )}
      </div>
      <div className="absolute right-1 top-1 z-10 hidden pointer-coarse:block">
        <DropdownMenu.Root>
          <DropdownMenu.Trigger asChild>
            <button
              ref={menuButtonRef}
              type="button"
              className="ui-icon-button size-8 bg-bg-elevated"
              title="Message actions"
              aria-label="Message actions"
            >
              <MoreHorizontal className="size-5" />
            </button>
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content
              onCloseAutoFocus={(event) => {
                if (moveFocus.current) event.preventDefault();
                moveFocus.current = false;
              }}
              align="end"
              sideOffset={4}
              className="ui-menu"
            >
              <DropdownMenu.Item
                onSelect={() => {
                  moveFocus.current = true;
                  onReply();
                }}
                className="ui-menu-item"
              >
                <Reply className="size-4" /> Reply
              </DropdownMenu.Item>
              <DropdownMenu.Item
                disabled={!canAddReactions}
                onSelect={() => {
                  setMobileAnchor(true);
                  setShowEmojiPicker(true);
                }}
                className="ui-menu-item"
              >
                <Smile className="size-4" /> Add reaction
              </DropdownMenu.Item>
              {isAuthor && (
                <DropdownMenu.Item
                  onSelect={() => {
                    moveFocus.current = true;
                    onEdit();
                  }}
                  className="ui-menu-item"
                >
                  <Pencil className="size-4" /> Edit message
                </DropdownMenu.Item>
              )}
              {canDelete && (
                <DropdownMenu.Item
                  onSelect={() => setConfirmDelete(true)}
                  className="ui-menu-item text-destructive"
                >
                  <Trash2 className="size-4" /> Delete message
                </DropdownMenu.Item>
              )}
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
      </div>
      {showEmojiPicker && (
        <EmojiPickerPopover
          open
          onClose={() => setShowEmojiPicker(false)}
          onEmojiSelect={(emoji) => {
            (mobileAnchor ? menuButtonRef : emojiButtonRef).current?.focus();
            void onAddReaction(messageId, emoji.native);
            setShowEmojiPicker(false);
          }}
          anchorRef={mobileAnchor ? menuButtonRef : emojiButtonRef}
        />
      )}
      <Dialog
        open={confirmDelete}
        onClose={() => {
          if (!pending) {
            setConfirmDelete(false);
            setError("");
          }
        }}
        title="Delete message?"
        description="This will permanently remove the message from the conversation."
      >
        {error && (
          <div className="ui-dialog-body">
            <Notice tone="error">{error}</Notice>
          </div>
        )}
        <div className="ui-dialog-footer">
          <Button onClick={() => setConfirmDelete(false)} disabled={pending}>
            Cancel
          </Button>
          <Button variant="danger" disabled={pending} onClick={deleteMessage}>
            {pending && <Loader2 className="size-4 animate-spin" />}Delete message
          </Button>
        </div>
      </Dialog>
    </>
  );
}
