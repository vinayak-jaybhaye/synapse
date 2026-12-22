"use client";

import { isComposing } from "./composerKeys";
import { Button } from "../ui/Button";

import React, { useState, useRef, useEffect, useCallback } from "react";

interface MessageEditFormProps {
  initialContent: string;
  onSubmit: (content: string) => Promise<void>;
  onCancel: () => void;
}

export default function MessageEditForm({
  initialContent,
  onSubmit,
  onCancel,
}: MessageEditFormProps) {
  const [editContent, setEditContent] = useState(initialContent);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const adjustHeight = useCallback(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 250)}px`;
  }, []);

  // Auto-resize on mount and when content changes
  useEffect(() => {
    adjustHeight();
  }, [editContent, adjustHeight]);

  // Focus + select all on mount
  useEffect(() => {
    const el = textareaRef.current;
    if (el) {
      el.focus();
      el.setSelectionRange(el.value.length, el.value.length);
    }
  }, []);

  const handleEditSubmit = async () => {
    if (!editContent.trim()) return;
    await onSubmit(editContent.trim());
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (isComposing(e.nativeEvent)) return;
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleEditSubmit();
    }
    if (e.key === "Escape") {
      onCancel();
    }
  };

  return (
    <div className="mt-1.5 flex flex-col gap-1.5 w-full">
      <textarea
        ref={textareaRef}
        value={editContent}
        onChange={(e) => setEditContent(e.target.value)}
        onKeyDown={handleKeyDown}
        aria-label="Edit message"
        rows={1}
        className="ui-input ui-reading resize-none scrollbar-thin overflow-y-auto"
      />
      <div className="flex items-center justify-between flex-wrap gap-2">
        <span className="text-xs text-text-muted">Enter to save · Esc to cancel</span>
        <div className="flex items-center gap-1.5">
          <Button variant="ghost" compact onClick={onCancel}>
            Cancel
          </Button>
          <Button
            variant="primary"
            compact
            onClick={handleEditSubmit}
            disabled={!editContent.trim()}
          >
            Save
          </Button>
        </div>
      </div>
    </div>
  );
}
