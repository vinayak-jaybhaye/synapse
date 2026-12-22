"use client";
import { useDraftStore } from "../../store/draft-store";
import type { Message } from "../../types";

import React, { useEffect, useRef, useState } from "react";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import { useBlockStore } from "../../store/block-store";
import { useMessages } from "../../services/query/useMessages";
import { useChannels } from "../../services/query/useChannels";
import { useDMs } from "../../services/query/useDMs";
import { useUIStore } from "../../store/ui-store";
import { Hash, Loader2, ArrowDown, Bell, MessageCircle, X, Plus, Compass } from "lucide-react";
import ConversationStart from "./ConversationStart";
import MessageTimeline from "./MessageTimeline";
import Avatar from "../ui/Avatar";
import { Button } from "../ui/Button";
import EmptyState from "../ui/EmptyState";
import Notice from "../ui/Notice";
import { useGuilds } from "../../services/query/useGuilds";
import MessageComposer, { SkipToComposer } from "../chat/MessageComposer";
import TypingIndicator from "./TypingIndicator";
import { useChannelPermissions } from "../../hooks/usePermissions";
import { UserSummary } from "../../types";
import VoiceChannelView from "../voice/VoiceChannelView";
import { useUserProfile } from "../../features/profile/api/use-profile";
import InboxPopover from "./InboxPopover";
import { useUnreadCount } from "../../services/query/useNotifications";

interface ChatAreaProps {
  navigationButton: React.ReactNode;
  membersButton: React.ReactNode;
  browseChannels?: React.MouseEventHandler<HTMLButtonElement>;
}

export default function ChatArea({
  navigationButton,
  membersButton,
  browseChannels,
}: ChatAreaProps) {
  const { activeChannelId } = useChannelStore();
  const { showInbox, setShowInbox } = useUIStore();

  const inboxButtonRef = useRef<HTMLButtonElement>(null);
  const { data: unreadData } = useUnreadCount();
  const unreadCount = unreadData?.count || 0;

  const { activeGuildId } = useGuildStore();
  const { channels, isLoading: channelsLoading } = useChannels(activeGuildId || undefined);
  const { guilds } = useGuilds();
  const activeGuild = guilds.find((guild) => guild.id === activeGuildId);
  const { dms } = useDMs();

  const activeChannel = channels.find((c) => c.id === activeChannelId);

  const isPendingDM = activeChannelId?.startsWith("pending-dm-");
  const targetUserId = isPendingDM ? activeChannelId?.replace("pending-dm-", "") : null;
  const { data: targetProfile } = useUserProfile(targetUserId || "", !!targetUserId);

  let activeDM = (dms || []).find((d) => d.channel_id === activeChannelId);
  if (isPendingDM && targetProfile) {
    activeDM = {
      channel_id: activeChannelId!,
      recipient: targetProfile as unknown as UserSummary,
    };
  }
  const { canManageMessages, canAddReactions, canSendMessages } = useChannelPermissions(
    activeChannel?.permissions,
    !!activeDM,
  );

  const isVoiceChannel = activeChannel?.type === 1;

  const isBlocked = useBlockStore((s) => s.isBlocked);
  const isDMBlocked = activeDM ? isBlocked(activeDM.recipient.id) : false;

  const {
    messages,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
    isLoading,
    error: messagesError,
    editMessage,
    deleteMessage,
    addReaction,
    removeReaction,
  } = useMessages(!isVoiceChannel && !isPendingDM ? activeChannelId || undefined : undefined);

  const scrollRef = useRef<HTMLDivElement>(null);
  const observerRef = useRef<HTMLDivElement>(null);
  const [showScrollBottomBtn, setShowScrollBottomBtn] = useState(false);
  const draftKey = activeDM ? `dm-${activeDM.recipient.id}` : (activeChannelId ?? "");
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const replyTarget = useDraftStore((state) => state.drafts[draftKey]?.reply);
  const setReplyTarget = React.useCallback(
    (reply: Message | null) => {
      useDraftStore.getState().update(draftKey, { reply });
      composerRef.current?.focus();
    },
    [draftKey],
  );

  // 1. Infinite scroll: intersection observer at top of list
  useEffect(() => {
    const observerTarget = observerRef.current;
    if (!observerTarget || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasNextPage && !isFetchingNextPage) {
          // Store height before fetching older messages to maintain scroll position
          const container = scrollRef.current;
          const previousScrollHeight = container ? container.scrollHeight : 0;

          fetchNextPage().then(() => {
            requestAnimationFrame(() => {
              if (container) {
                // Adjust scroll position to prevent jumping
                container.scrollTop = container.scrollHeight - previousScrollHeight;
              }
            });
          });
        }
      },
      { threshold: 0.1 },
    );

    observer.observe(observerTarget);
    return () => {
      observer.unobserve(observerTarget);
    };
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, messages.length]);

  // 2. Scroll to bottom helper
  const scrollToBottom = (behavior: ScrollBehavior = "auto") => {
    if (scrollRef.current) {
      scrollRef.current.scrollTo({ top: scrollRef.current.scrollHeight, behavior });
    }
  };

  // 3. Scroll to bottom on channel change
  useEffect(() => {
    if (activeChannelId) {
      scrollToBottom();
      // Second tick to account for loading DOM elements
      setTimeout(scrollToBottom, 80);
    }
  }, [activeChannelId]);

  // 4. Scroll anchor: scroll to bottom on new message if already near bottom
  const prevMsgLength = useRef(messages.length);
  useEffect(() => {
    const container = scrollRef.current;
    if (!container) return;

    const isNearBottom =
      container.scrollHeight - container.scrollTop - container.clientHeight < 150;

    if (messages.length > prevMsgLength.current) {
      if (isNearBottom) {
        scrollToBottom("smooth");
      } else {
        setShowScrollBottomBtn(true);
      }
    }
    prevMsgLength.current = messages.length;
  }, [messages.length]);

  // Handle scroll events to toggle scroll-to-bottom indicator button
  const handleScroll = () => {
    const container = scrollRef.current;
    if (!container) return;

    const scrolledUp = container.scrollHeight - container.scrollTop - container.clientHeight > 300;
    setShowScrollBottomBtn(scrolledUp);
  };

  const { selectChannel } = useChannelStore();

  const handleEdit = React.useCallback(
    async (messageId: string, content: string) => {
      await editMessage({ messageId, content });
    },
    [editMessage],
  );

  const handleDelete = React.useCallback(
    async (messageId: string) => {
      await deleteMessage(messageId);
    },
    [deleteMessage],
  );

  const handleAddReaction = React.useCallback(
    async (messageId: string, emoji: string) => {
      await addReaction({ messageId, emoji });
    },
    [addReaction],
  );

  const handleRemoveReaction = React.useCallback(
    async (messageId: string, emoji: string) => {
      await removeReaction({ messageId, emoji });
    },
    [removeReaction],
  );

  if (isVoiceChannel && activeChannel) {
    return (
      <VoiceChannelView
        key={activeChannel.id}
        channelId={activeChannel.id}
        channelName={activeChannel.name}
        navigationButton={navigationButton}
      />
    );
  }

  const inbox = (
    <div className="relative">
      <button
        ref={inboxButtonRef}
        type="button"
        onClick={() => setShowInbox(!showInbox)}
        className="ui-icon-button relative"
        aria-label="Notifications inbox"
        title="Notifications inbox"
        aria-expanded={showInbox}
      >
        <Bell className="size-5" />
        {unreadCount > 0 && (
          <span className="absolute right-0 top-0 min-w-4 rounded-full border-2 border-bg-primary bg-destructive-solid px-1 text-xs font-semibold text-white">
            {unreadCount > 99 ? "99+" : unreadCount}
          </span>
        )}
      </button>
      <InboxPopover
        open={showInbox}
        onClose={() => setShowInbox(false)}
        anchorRef={inboxButtonRef}
      />
    </div>
  );

  if (!activeChannelId || (!activeChannel && !activeDM)) {
    return (
      <main className="flex h-full min-h-0 flex-col bg-bg-primary">
        <header className="ui-panel-header conversation-inset justify-between">
          <div className="flex min-w-0 items-center gap-2">
            {navigationButton}
            <span className="truncate text-sm font-semibold">
              {activeGuild?.name || "Overview"}
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            {inbox}
            {membersButton}
          </div>
        </header>
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
          {channelsLoading && activeGuildId ? (
            <div role="status" className="m-auto flex items-center gap-2 text-sm text-text-muted">
              <Loader2 className="size-5 animate-spin text-accent-text" /> Loading channels…
            </div>
          ) : activeGuild ? (
            <EmptyState
              className="m-auto w-full min-w-0 [overflow-wrap:anywhere] [&>div]:max-w-full"
              icon={Hash}
              title={activeGuild.name}
              description={activeGuild.description || "Choose a channel to join the conversation."}
            >
              {channels
                .filter((channel) => channel.type === 0)
                .slice(0, 3)
                .map((channel) => (
                  <Button
                    key={channel.id}
                    className="max-w-full"
                    onClick={() => selectChannel(channel.id)}
                  >
                    <Hash className="size-4 text-text-muted" />
                    <span className="truncate">{channel.name}</span>
                  </Button>
                ))}
              {browseChannels && (
                <Button variant="ghost" onClick={browseChannels}>
                  Browse channels
                </Button>
              )}
            </EmptyState>
          ) : (
            <EmptyState
              className="m-auto w-full min-w-0 [overflow-wrap:anywhere] [&>div]:max-w-full"
              icon={MessageCircle}
              title="Your conversations"
              description="Start a direct message, create a community, or join one with an invite."
            >
              <Button variant="primary" onClick={() => useUIStore.getState().setShowCreateDM(true)}>
                <Plus className="size-4" /> New message
              </Button>
              <Button onClick={() => useUIStore.getState().setShowJoinGuild(true)}>
                <Compass className="size-4" /> Join a server
              </Button>
              <Button
                variant="ghost"
                onClick={() => useUIStore.getState().setShowCreateGuild(true)}
              >
                Create a server
              </Button>
            </EmptyState>
          )}
        </div>
      </main>
    );
  }

  const title = activeDM
    ? activeDM.recipient.display_name || activeDM.recipient.username
    : activeChannel?.name;
  return (
    <main className="flex h-full min-h-0 w-full flex-col bg-bg-primary relative">
      <header className="ui-panel-header bg-bg-primary conversation-inset">
        {navigationButton}
        <div className="conversation-column flex items-center justify-between gap-3">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            {activeDM ? (
              <Avatar
                id={activeDM.recipient.id}
                name={title || "Conversation"}
                mediaKey={activeDM.recipient.avatar_key}
                className="size-9"
              />
            ) : (
              <span className="hidden size-9 shrink-0 items-center justify-center rounded-lg min-[380px]:flex bg-bg-elevated text-text-secondary">
                <Hash className="size-5" />
              </span>
            )}
            <div className="min-w-0 flex-1">
              <h1 className="truncate text-base font-semibold tracking-tight">{title}</h1>
              <p
                title={activeChannel?.topic || undefined}
                className="truncate text-xs text-text-muted"
              >
                {activeDM
                  ? `@${activeDM.recipient.username}`
                  : activeChannel?.topic || "Text channel"}
              </p>
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            {inbox}
            {membersButton}
          </div>
        </div>
      </header>

      {canSendMessages && !isDMBlocked && <SkipToComposer input={composerRef} />}
      <div
        ref={scrollRef}
        onScroll={handleScroll}
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain conversation-inset"
        role="region"
        aria-label={`Messages in ${title}`}
      >
        <div className="conversation-column flex min-h-full flex-col justify-end pb-4">
          {hasNextPage && (
            <div
              ref={observerRef}
              className="flex h-9 items-center justify-center text-xs text-text-muted"
            >
              {isFetchingNextPage ? (
                <Loader2 className="size-5 animate-spin text-accent-text" />
              ) : (
                "Load earlier messages"
              )}
            </div>
          )}
          {!hasNextPage && !isLoading && !messagesError && (
            <ConversationStart
              conversation={
                activeDM
                  ? { kind: "dm", recipient: activeDM.recipient }
                  : { kind: "text", name: activeChannel?.name ?? "" }
              }
              empty={messages.length === 0}
              canSend={canSendMessages && !isDMBlocked}
            />
          )}
          {isLoading ? (
            <div role="status" className="flex flex-1 items-center justify-center py-16">
              <Loader2 className="size-6 animate-spin text-accent-text" />
              <span className="sr-only">Loading messages</span>
            </div>
          ) : messagesError ? (
            <Notice tone="error">Messages could not be loaded. Please try again.</Notice>
          ) : (
            <MessageTimeline
              messages={messages}
              onReply={setReplyTarget}
              onEdit={handleEdit}
              onDelete={handleDelete}
              onAddReaction={handleAddReaction}
              onRemoveReaction={handleRemoveReaction}
              canManageMessages={canManageMessages}
              canAddReactions={canAddReactions}
            />
          )}
        </div>
      </div>

      {/* Floating Scroll to Bottom Indicator */}
      {showScrollBottomBtn && (
        <button
          onClick={() => scrollToBottom("smooth")}
          className="ui-button ui-button-secondary absolute bottom-24 right-6 z-20 shadow-md"
          title="Scroll to bottom"
          aria-label="Scroll to bottom"
        >
          <ArrowDown className="size-4" /> Latest messages
        </button>
      )}

      {/* Message Composer & Reply Target Bar */}
      <div className="shrink-0 bg-bg-primary z-10 conversation-inset pb-4">
        <div className="conversation-column">
          {replyTarget && (
            <div className="bg-bg-secondary border border-border-custom border-b-0 rounded-t-xl px-4 py-2 flex items-center justify-between text-xs text-text-secondary">
              <div className="flex items-center gap-1.5 truncate">
                <span>Replying to</span>
                <span className="font-semibold text-text-primary">
                  @
                  {replyTarget.author?.display_name ||
                    replyTarget.author?.username ||
                    replyTarget.author_id.substring(0, 5)}
                </span>
                <span className="truncate italic">
                  &quot;{replyTarget.content || "deleted message"}&quot;
                </span>
              </div>
              <button
                onClick={() => setReplyTarget(null)}
                className="text-text-muted hover:text-text-primary p-0.5 rounded cursor-pointer"
                aria-label="Cancel reply"
              >
                <X className="size-4" />
              </button>
            </div>
          )}
          <div className="relative">
            <TypingIndicator
              channelId={activeChannelId}
              dmRecipientName={
                activeDM
                  ? activeDM.recipient.display_name || activeDM.recipient.username
                  : undefined
              }
            />
            {isDMBlocked ? (
              <div className="bg-bg-secondary border border-border-custom text-text-muted rounded-lg p-3 text-sm text-center select-none font-medium mt-2">
                You have blocked this user.
              </div>
            ) : (
              <MessageComposer
                textareaRef={composerRef}
                channelId={activeChannelId}
                placeholder={`Message ${activeDM ? `@${activeDM.recipient.username}` : `#${activeChannel?.name}`}`}
                onSent={() => scrollToBottom("smooth")}
                key={draftKey}
                draftKey={draftKey}
                permissions={activeDM ? undefined : activeChannel?.permissions}
                isDM={!!activeDM}
                guildId={activeGuildId || undefined}
              />
            )}
          </div>
        </div>
      </div>
    </main>
  );
}
