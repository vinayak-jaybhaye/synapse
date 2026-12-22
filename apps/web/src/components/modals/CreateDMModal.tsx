"use client";

import { logError } from "@/lib/logging";
import React, { useState, useEffect } from "react";
import { Search, Loader2, MessageCircle } from "lucide-react";
import { useDMs } from "../../services/query/useDMs";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import { normalizeError } from "../../lib/api";
import { usersApi } from "../../services/api/users";
import { UserSummary } from "../../types";
import Dialog from "../ui/Dialog";
import Avatar from "../ui/Avatar";
import Notice from "../ui/Notice";
import EmptyState from "../ui/EmptyState";

interface CreateDMModalProps {
  open: boolean;
  onClose: () => void;
}

export default function CreateDMModal({ open, onClose }: CreateDMModalProps) {
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<UserSummary[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [error, setError] = useState("");
  const { dms } = useDMs();
  const { selectChannel } = useChannelStore();
  const { selectGuild } = useGuildStore();
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (!open) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setSearchQuery("");
      setSearchResults([]);
      setIsSearching(false);
      setError("");
    }
  }, [open]);

  useEffect(() => {
    if (!open || !searchQuery.trim()) return;
    let active = true;
    const delayDebounceFn = setTimeout(async () => {
      setIsSearching(true);
      try {
        const results = await usersApi.search(searchQuery.trim());
        if (active) setSearchResults(results || []);
      } catch (err) {
        logError("Search failed:", err, "warn");
        if (active) {
          setSearchResults([]);
          setError("Could not search users. Try again.");
        }
      } finally {
        if (active) setIsSearching(false);
      }
    }, 300);
    return () => {
      active = false;
      clearTimeout(delayDebounceFn);
    };
  }, [open, searchQuery]);

  if (!open) return null;

  const handleCreateDM = async (userId: string) => {
    if (!userId.trim()) return;

    try {
      setIsSubmitting(true);
      setError("");
      const existingDM = dms?.find((d) => d.recipient.id === userId);
      selectGuild(null);
      if (existingDM) {
        selectChannel(existingDM.channel_id);
      } else {
        selectChannel(`pending-dm-${userId}`);
      }

      onClose();
    } catch (err: unknown) {
      setError(normalizeError(err).message);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!searchQuery.trim()) {
      setError("User ID or username is required.");
      return;
    }
    const exact = searchResults.find(
      (user) =>
        user.id === searchQuery.trim() ||
        user.username.toLowerCase() === searchQuery.trim().toLowerCase(),
    );
    if (exact) void handleCreateDM(exact.id);
    else if (/^\d+$/.test(searchQuery.trim())) void handleCreateDM(searchQuery.trim());
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="New direct message"
      description="Find a person by username or user ID."
    >
      <form onSubmit={handleSubmit} className="ui-dialog-body flex min-h-[300px] flex-col">
        <div className="relative">
          <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-text-muted" />
          <input
            autoFocus
            type="search"
            value={searchQuery}
            onChange={(event) => {
              setSearchQuery(event.target.value);
              setError("");
              setSearchResults([]);
              setIsSearching(!!event.target.value.trim());
            }}
            aria-label="Find a user"
            placeholder="Search people"
            className="ui-input pl-9 pr-10"
          />
          {isSearching && (
            <Loader2 className="absolute right-3 top-1/2 size-4 -translate-y-1/2 animate-spin text-accent-text" />
          )}
        </div>
        {error && (
          <Notice tone="error" className="mt-3">
            {error}
          </Notice>
        )}
        <div className="mt-3 max-h-72 flex-1 space-y-1 overflow-y-auto">
          {searchResults.map((user) => (
            <button
              key={user.id}
              type="button"
              onClick={() => void handleCreateDM(user.id)}
              disabled={isSubmitting}
              className="ui-nav-row py-2 text-left"
            >
              <Avatar
                id={user.id}
                name={user.display_name || user.username}
                mediaKey={user.avatar_key}
              />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-semibold">
                  {user.display_name || user.username}
                </span>
                <span className="block truncate text-xs text-text-muted">@{user.username}</span>
              </span>
              <MessageCircle className="size-4 text-text-muted" />
            </button>
          ))}
          {!searchResults.length && !isSearching && (
            <EmptyState
              icon={Search}
              title={searchQuery.trim() ? "No matching people" : "Find a person"}
              description={
                searchQuery.trim()
                  ? "Try a different username or ID."
                  : "Search to start a conversation."
              }
              className="py-8"
            />
          )}
        </div>
      </form>
    </Dialog>
  );
}
