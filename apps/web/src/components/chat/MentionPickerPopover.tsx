/* eslint-disable @next/next/no-img-element */
"use client";

import { mentionKey } from "./composerKeys";
import React, { useId, useEffect, useRef, useState, useMemo } from "react";
import { useMembers } from "../../services/query/useMembers";
import { getMediaUrl } from "../../lib/media";
import { Member } from "../../types";

interface MentionPickerPopoverProps {
  open: boolean;
  query: string;
  guildId?: string;
  onSelect: (member: Member) => void;
  onClose: () => void;
  anchorRef: React.RefObject<HTMLTextAreaElement | null>;
}

export default function MentionPickerPopover({
  open,
  query,
  guildId,
  onSelect,
  onClose,
  anchorRef,
}: MentionPickerPopoverProps) {
  const listId = useId();
  const popoverRef = useRef<HTMLDivElement>(null);
  const [activeIndex, setActiveIndex] = useState(0);
  const { members } = useMembers(guildId);

  const filtered = useMemo(() => {
    if (!members || members.length === 0) return [];
    const q = query.toLowerCase();
    return members
      .filter((m: Member) => {
        const username = m.username?.toLowerCase() || "";
        const displayName = (m.display_name || "").toLowerCase();
        const nickname = (m.nickname || "").toLowerCase();
        return username.includes(q) || displayName.includes(q) || nickname.includes(q);
      })
      .slice(0, 10);
  }, [members, query]);

  // Reset active index when filtered list changes
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setActiveIndex(0);
  }, [filtered.length, query]);

  // Only take keys from this input. An empty search must never trap Tab or Enter.
  useEffect(() => {
    const input = anchorRef.current;
    if (!open || !input) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      const action = mentionKey(event, filtered.length > 0);
      if (!action) return;
      event.preventDefault();
      event.stopPropagation();
      if (action === "close") onClose();
      else if (action === "select") onSelect(filtered[activeIndex] ?? filtered[0]);
      else {
        const delta = action === "next" ? 1 : -1;
        setActiveIndex((prev) => (prev + delta + filtered.length) % filtered.length);
      }
    };
    input.addEventListener("keydown", handleKeyDown);
    return () => input.removeEventListener("keydown", handleKeyDown);
  }, [open, filtered, activeIndex, onSelect, onClose, anchorRef]);

  // Click outside
  useEffect(() => {
    if (!open) return;

    const handleClickOutside = (e: MouseEvent) => {
      if (
        popoverRef.current &&
        !popoverRef.current.contains(e.target as Node) &&
        anchorRef.current &&
        !anchorRef.current.contains(e.target as Node)
      ) {
        onClose();
      }
    };

    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, [open, onClose, anchorRef]);

  // Keep focus in the text field while exposing the active suggestion to readers.
  useEffect(() => {
    const input = anchorRef.current;
    if (!input || !open || !filtered[activeIndex]) return;
    input.setAttribute("aria-controls", listId);
    input.setAttribute("aria-activedescendant", `${listId}-${activeIndex}`);
    return () => {
      input.removeAttribute("aria-controls");
      input.removeAttribute("aria-activedescendant");
    };
  }, [anchorRef, open, listId, activeIndex, filtered]);

  // Scroll the active item into view
  useEffect(() => {
    if (!open) return;
    const activeEl = popoverRef.current?.querySelector(`[data-mention-index="${activeIndex}"]`);
    activeEl?.scrollIntoView({ block: "nearest" });
  }, [activeIndex, open]);

  if (!open || filtered.length === 0) return null;

  return (
    <div
      ref={popoverRef}
      id={listId}
      className="absolute bottom-full left-0 right-0 mb-1 z-50 max-h-[240px] overflow-y-auto bg-bg-secondary/95 backdrop-blur-md rounded-lg border border-border-custom shadow-2xl animate-fadeIn"
      role="listbox"
      aria-label="Mention suggestions"
    >
      <div className="p-1">
        <div className="px-2 py-1.5 text-xs font-semibold text-text-muted uppercase tracking-wide">
          Members
        </div>
        {filtered.map((member: Member, index: number) => {
          const displayName = member.nickname || member.display_name || member.username;
          return (
            <button
              key={member.user_id}
              id={`${listId}-${index}`}
              data-mention-index={index}
              type="button"
              role="option"
              tabIndex={-1}
              onMouseDown={(event) => event.preventDefault()}
              aria-selected={index === activeIndex}
              className={`w-full flex items-center gap-2.5 px-2 py-1.5 rounded-md text-left transition-colors cursor-pointer ${
                index === activeIndex
                  ? "bg-accent/20 text-text-primary"
                  : "text-text-secondary hover:bg-bg-tertiary hover:text-text-primary"
              }`}
              onClick={() => onSelect(member)}
              onMouseEnter={() => setActiveIndex(index)}
            >
              {member.avatar_key ? (
                <img
                  src={getMediaUrl(member.avatar_key)}
                  alt={displayName}
                  className="w-6 h-6 rounded-full object-cover shrink-0"
                />
              ) : (
                <div className="w-6 h-6 rounded-full bg-accent flex items-center justify-center text-accent-foreground text-xs font-bold shrink-0">
                  {(member.username || "?")[0].toUpperCase()}
                </div>
              )}
              <div className="flex flex-col min-w-0">
                <span className="text-sm font-medium truncate">{displayName}</span>
                {displayName !== member.username && (
                  <span className="text-xs text-text-muted truncate">{member.username}</span>
                )}
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}
