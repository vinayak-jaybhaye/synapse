"use client";
import { useDraftStore } from "../../store/draft-store";
import type { Message } from "../../types";

import { logError } from "@/lib/logging";
import React, { useEffect, useRef, useState, useCallback } from "react";
import {
  Loader2,
  MessageSquare,
  Users,
  Maximize,
  Minimize,
  Volume2,
  X,
  ArrowDown,
} from "lucide-react";
import { useGuildStore } from "../../store/guild-store";
import { useChannels } from "../../services/query/useChannels";
import { ConnectionState, RoomEvent, RemoteTrackPublication } from "livekit-client";
import { useVoice } from "../../features/voice/useVoice";
import ParticipantTile from "./ParticipantTile";
import { useMessages } from "../../services/query/useMessages";
import ConversationStart from "../chat/ConversationStart";
import Notice from "../ui/Notice";
import MessageTimeline from "../chat/MessageTimeline";
import MessageComposer from "../chat/MessageComposer";
import TypingIndicator from "../chat/TypingIndicator";
import { useChannelPermissions } from "../../hooks/usePermissions";

import VoiceControls, { VoiceStatus } from "./VoiceControls";
import VoicePreview from "./VoicePreview";
import VoiceDeviceSettings from "./VoiceDeviceSettings";
import { VoiceParticipant } from "../../features/voice/types";

interface VoiceChannelViewProps {
  navigationButton: React.ReactNode;
  channelName: string;
  channelId: string;
}

interface GridItem {
  id: string; // "user_id-camera" or "user_id-screenshare"
  user_id: string;
  type: "camera" | "screenshare";
  participant: VoiceParticipant;
}

export default function VoiceChannelView({
  channelName,
  channelId,
  navigationButton,
}: VoiceChannelViewProps) {
  const {
    room,
    connectionState,
    participants,
    activeChannelId: voiceChannelId,
    transition,
  } = useVoice();
  const { activeGuildId } = useGuildStore();
  const { channels } = useChannels(activeGuildId || undefined);

  const activeChannelId = channelId;
  const isCurrentCall = voiceChannelId === channelId;
  const channel = channels.find((c) => c.id === channelId);
  const {
    canSendMessages,
    canManageMessages,
    canAddReactions,
    canMuteMembers,
    canDeafenMembers,
    canMoveMembers,
    canConnect,
  } = useChannelPermissions(channel?.permissions, false);

  const isConnected = isCurrentCall && connectionState === ConnectionState.Connected && !transition;
  const participantArray = React.useMemo(
    () =>
      Array.from(participants.values()).filter(
        (participant) =>
          participant.channel_id === channelId &&
          (!isCurrentCall ||
            !room ||
            participant.user_id === room.localParticipant.identity ||
            room.remoteParticipants.has(participant.user_id)),
      ),
    [participants, channelId, isCurrentCall, room],
  );

  // ── Layout States ────────────────────────────────────────────────────────
  const [focusedId, setFocusedId] = useState<string | null>(null);
  const [pinnedIds, setPinnedIds] = useState<string[]>([]);
  const [customOrder, setCustomOrder] = useState<string[]>([]);
  const [isFullscreen, setIsFullscreen] = useState<boolean>(false);

  // Panel States: "chat" | "participants" | null
  const [activePanel, setActivePanel] = useState<"chat" | "participants" | null>(null);

  // Sidebar Resizing States
  const [sidebarWidth, setSidebarWidth] = useState<number>(320);
  const [isResizing, setIsResizing] = useState<boolean>(false);

  // ── Chat State ───────────────────────────────────────────────────────────
  const {
    messages,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
    isLoading: isChatLoading,
    error: chatError,
    editMessage,
    deleteMessage,
    addReaction,
    removeReaction,
  } = useMessages(activeChannelId || undefined);

  const draftKey = `voice-chat-${activeChannelId}`;
  const replyTarget = useDraftStore((state) => state.drafts[draftKey]?.reply);
  const setReplyTarget = React.useCallback(
    (reply: Message | null) => {
      useDraftStore.getState().update(draftKey, { reply });
    },
    [draftKey],
  );
  const scrollRef = useRef<HTMLDivElement>(null);
  const observerRef = useRef<HTMLDivElement>(null);
  const [showScrollBottomBtn, setShowScrollBottomBtn] = useState(false);

  const startWidthRef = useRef(320);
  const startXRef = useRef(0);

  const startResizing = useCallback(
    (e: React.MouseEvent) => {
      e.preventDefault();
      startXRef.current = e.clientX;
      startWidthRef.current = sidebarWidth;
      setIsResizing(true);
    },
    [sidebarWidth],
  );

  useEffect(() => {
    if (!isResizing) return;

    const handleMouseMove = (e: MouseEvent) => {
      const deltaX = startXRef.current - e.clientX; // drag left to increase width
      const newWidth = Math.max(240, Math.min(480, startWidthRef.current + deltaX));
      setSidebarWidth(newWidth);
    };

    const handleMouseUp = () => {
      setIsResizing(false);
    };

    document.addEventListener("mousemove", handleMouseMove);
    document.addEventListener("mouseup", handleMouseUp);
    return () => {
      document.removeEventListener("mousemove", handleMouseMove);
      document.removeEventListener("mouseup", handleMouseUp);
    };
  }, [isResizing]);

  // Sync custom order when participants change
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setCustomOrder((prev) => {
      const participantIds = participantArray.map((p) => p.user_id);
      const filtered = prev.filter((id) => participantIds.includes(id));
      const newIds = participantIds.filter((id) => !filtered.includes(id));
      const next = [...filtered, ...newIds];
      if (prev.length === next.length && prev.every((v, i) => v === next[i])) {
        return prev;
      }
      return next;
    });
  }, [participantArray]);

  // Auto-scroll chat to bottom
  const scrollToBottom = (behavior: ScrollBehavior = "auto") => {
    if (scrollRef.current) {
      scrollRef.current.scrollTo({ top: scrollRef.current.scrollHeight, behavior });
    }
  };

  useEffect(() => {
    if (activePanel === "chat") {
      scrollToBottom();
      setTimeout(scrollToBottom, 80);
    }
  }, [messages.length, activePanel]);

  // Handle scroll events to toggle scroll-to-bottom indicator button
  const handleScroll = () => {
    const container = scrollRef.current;
    if (!container) return;
    const scrolledUp = container.scrollHeight - container.scrollTop - container.clientHeight > 300;
    setShowScrollBottomBtn(scrolledUp);
  };

  // Infinite scroll hook for chat history
  useEffect(() => {
    const observerTarget = observerRef.current;
    if (!observerTarget || !hasNextPage || activePanel !== "chat") return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasNextPage && !isFetchingNextPage) {
          const container = scrollRef.current;
          const previousScrollHeight = container ? container.scrollHeight : 0;

          fetchNextPage().then(() => {
            requestAnimationFrame(() => {
              if (container) {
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
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, messages.length, activePanel]);

  // Fullscreen toggler
  const toggleFullscreen = () => {
    if (!document.fullscreenElement) {
      document.documentElement
        .requestFullscreen()
        .then(() => {
          setIsFullscreen(true);
        })
        .catch((err) => logError("Failed to enter fullscreen", err));
    } else {
      document.exitFullscreen();
      setIsFullscreen(false);
    }
  };

  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(!!document.fullscreenElement);
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  // Drag and Drop ordering callbacks
  const [draggedId, setDraggedId] = useState<string | null>(null);

  const handleDragStart = (e: React.DragEvent, id: string) => {
    setDraggedId(id);
    e.dataTransfer.effectAllowed = "move";
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
  };

  const handleDrop = (e: React.DragEvent, targetId: string) => {
    e.preventDefault();
    if (!draggedId || draggedId === targetId) return;

    setCustomOrder((prev) => {
      const idx1 = prev.indexOf(draggedId);
      const idx2 = prev.indexOf(targetId);
      if (idx1 < 0 || idx2 < 0) return prev;
      const next = [...prev];
      next[idx1] = targetId;
      next[idx2] = draggedId;
      return next;
    });
    setDraggedId(null);
  };

  // Pinning handler
  const handlePinToggle = (id: string) => {
    setPinnedIds((prev) => (prev.includes(id) ? prev.filter((p) => p !== id) : [...prev, id]));
  };

  // Sorting & prioritizing participants
  const getPrioritizedParticipants = () => {
    const sorted = [...participantArray];

    sorted.sort((a, b) => {
      // 1. Pinned priority (by user ID)
      const aPinned =
        pinnedIds.includes(`${a.user_id}-camera`) || pinnedIds.includes(`${a.user_id}-screenshare`);
      const bPinned =
        pinnedIds.includes(`${b.user_id}-camera`) || pinnedIds.includes(`${b.user_id}-screenshare`);
      if (aPinned && !bPinned) return -1;
      if (!aPinned && bPinned) return 1;

      // Keep tiles stationary while participants speak.
      // Custom drag order priority
      const aIdx = customOrder.indexOf(a.user_id);
      const bIdx = customOrder.indexOf(b.user_id);
      if (aIdx !== -1 && bIdx !== -1) return aIdx - bIdx;

      return 0;
    });

    return sorted;
  };

  const sortedParticipants = getPrioritizedParticipants();

  // Convert sorted participants to distinct grid items (camera feed and screen share feed separately)
  const getGridItems = (participantsList: typeof sortedParticipants) => {
    const items: GridItem[] = [];

    participantsList.forEach((p) => {
      // Always add the camera/audio feed tile
      items.push({
        id: `${p.user_id}-camera`,
        user_id: p.user_id,
        type: "camera",
        participant: p,
      });

      // Add a separate screenshare tile if they are screen sharing
      if (p.screen_share && p.screenShareTrack) {
        items.push({
          id: `${p.user_id}-screenshare`,
          user_id: p.user_id,
          type: "screenshare",
          participant: p,
        });
      }
    });

    return items;
  };

  const gridItems = getGridItems(sortedParticipants);

  // Determine screen sharer
  const screenShareParticipant = participantArray.find((p) => p.screen_share && p.screenShareTrack);

  // Auto-focus screenshare when it starts, or return to grid when it stops
  const prevScreenShareIdRef = useRef<string | null>(null);
  useEffect(() => {
    const currentScreenShareId = screenShareParticipant?.user_id || null;
    const targetFocusId = currentScreenShareId ? `${currentScreenShareId}-screenshare` : null;

    if (currentScreenShareId && currentScreenShareId !== prevScreenShareIdRef.current) {
      setFocusedId(targetFocusId);
    } else if (
      !currentScreenShareId &&
      prevScreenShareIdRef.current &&
      focusedId === `${prevScreenShareIdRef.current}-screenshare`
    ) {
      setFocusedId(null);
    }
    prevScreenShareIdRef.current = currentScreenShareId;
  }, [screenShareParticipant?.user_id, focusedId]);

  // Manage video track subscriptions globally for the voice channel view
  useEffect(() => {
    if (!room || !isCurrentCall) return;

    const subscribeAllRemote = () => {
      room.remoteParticipants.forEach((participant) => {
        participant.videoTrackPublications.forEach((pub: RemoteTrackPublication) => {
          if (typeof pub.setSubscribed === "function") {
            pub.setSubscribed(true);
          }
        });
      });
    };

    subscribeAllRemote();

    const handleTrackPublished = (pub: RemoteTrackPublication) => {
      if (pub.kind === "video" && typeof pub.setSubscribed === "function") {
        pub.setSubscribed(true);
      }
    };

    room.on(RoomEvent.TrackPublished, handleTrackPublished);

    return () => {
      room.off(RoomEvent.TrackPublished, handleTrackPublished);
      // Unsubscribe all when VoiceChannelView is unmounted
      room.remoteParticipants.forEach((participant) => {
        participant.videoTrackPublications.forEach((pub: RemoteTrackPublication) => {
          if (typeof pub.setSubscribed === "function") {
            pub.setSubscribed(false);
          }
        });
      });
    };
  }, [room, isCurrentCall]);

  // Determine the grid item in focus
  const activeFocusItem = focusedId ? gridItems.find((item) => item.id === focusedId) : null;

  const getGridConfig = (count: number) => {
    if (count === 1) return "grid-cols-1 max-w-[560px]";
    if (count === 2)
      return "grid-cols-[repeat(auto-fit,minmax(min(100%,280px),1fr))] max-w-[960px]";
    return "grid-cols-[repeat(auto-fit,minmax(min(100%,220px),1fr))] max-w-[1200px]";
  };

  return (
    <div
      style={{ "--voice-panel-width": `${sidebarWidth}px` } as React.CSSProperties}
      className={`grid h-full w-full grid-cols-1 grid-rows-[auto_minmax(0,1fr)_auto] bg-bg-primary text-text-primary overflow-hidden font-sans relative ${activePanel ? "xl:grid-cols-[minmax(0,1fr)_min(45%,var(--voice-panel-width))]" : ""}`}
    >
      {/* Main Call Area */}
      <div className="contents">
        {/* Header */}
        <div className="ui-panel-header col-start-1 row-start-1 min-w-0 justify-between px-3 sm:px-5 bg-bg-primary z-10">
          <div className="flex items-center gap-3 min-w-0">
            {navigationButton}
            <div className="hidden min-[400px]:flex items-center justify-center size-9 rounded-lg bg-surface-selected text-accent-text shrink-0">
              <Volume2 className="h-4 w-4" />
            </div>
            <div className="flex flex-col min-w-0">
              <span className="font-semibold text-base text-text-primary truncate">
                {channelName}
              </span>
              {isCurrentCall ? (
                <VoiceStatus />
              ) : (
                <span className="text-xs text-text-muted">Voice preview</span>
              )}
            </div>
          </div>

          <div className="flex items-center gap-1 shrink-0">
            {isCurrentCall && <VoiceDeviceSettings />}
            {/* Compact Stats Info */}
            <div className="flex items-center gap-1.5 bg-bg-tertiary px-2 py-1.5 rounded-lg border border-border-custom text-xs text-text-secondary">
              <Users className="h-3.5 w-3.5 text-accent-text" />
              <span>
                {participantArray.length}
                <span className="hidden sm:inline">
                  {" "}
                  participant{participantArray.length !== 1 && "s"}
                </span>
              </span>
            </div>
          </div>
        </div>

        {/* Grid & Presentation Layout Container */}
        <div
          className={`col-start-1 row-start-2 min-h-0 min-w-0 overflow-y-auto p-3 sm:p-5 relative flex-col items-center ${activePanel ? "hidden xl:flex" : "flex"}`}
        >
          {!isCurrentCall ? (
            <VoicePreview
              guildId={activeGuildId}
              channelId={channelId}
              channelName={channelName}
              canConnect={canConnect}
              participants={participantArray}
            />
          ) : gridItems.length === 0 ? (
            <div className="m-auto flex flex-col items-center gap-3 text-center">
              <div className="flex size-16 items-center justify-center rounded-2xl bg-surface-selected text-accent-text">
                {isConnected ? (
                  <Volume2 className="size-7" />
                ) : (
                  <Loader2 className="size-7 animate-spin" />
                )}
              </div>
              <h2 className="font-semibold">
                {isConnected
                  ? "Waiting for participants"
                  : transition === "leaving"
                    ? "Disconnecting…"
                    : "Connecting to voice…"}
              </h2>
              <p className="text-sm text-text-secondary">
                {isConnected
                  ? "You're in the call."
                  : "Your call controls will be ready once connected."}
              </p>
            </div>
          ) : activeFocusItem ? (
            /* Focus Layout / Presentation Mode */
            <div className="flex flex-col xl:flex-row gap-3 w-full h-full min-h-0">
              {/* Focus Screen View */}
              <div className="flex-1 min-h-0 min-w-0 bg-bg-elevated rounded-2xl overflow-hidden border border-border-custom relative flex items-center justify-center group">
                <ParticipantTile
                  participant={activeFocusItem.participant}
                  type={activeFocusItem.type}
                  channelId={activeChannelId}
                  isFocused={true}
                  isPinned={pinnedIds.includes(activeFocusItem.id)}
                  onPinToggle={() => handlePinToggle(activeFocusItem.id)}
                  onFocusToggle={() => setFocusedId(null)}
                  canMuteMembers={canMuteMembers}
                  canDeafenMembers={canDeafenMembers}
                  canMoveMembers={canMoveMembers}
                />
              </div>

              {/* Focus Sidebar (Other Participants List) */}
              <div className="w-full xl:w-48 flex xl:flex-col gap-2 overflow-x-auto xl:overflow-y-auto xl:h-full shrink-0 select-none pb-2 xl:pb-0 scrollbar-none">
                {gridItems
                  .filter((item) => item.id !== activeFocusItem.id)
                  .map((item) => (
                    <div
                      key={item.id}
                      draggable
                      onDragStart={(e) => handleDragStart(e, item.user_id)}
                      onDragOver={handleDragOver}
                      onDrop={(e) => handleDrop(e, item.user_id)}
                      className="w-48 shrink-0 xl:w-full aspect-video rounded-xl overflow-hidden border border-border-custom hover:border-accent-border shadow transition-colors relative bg-bg-secondary"
                    >
                      <ParticipantTile
                        participant={item.participant}
                        type={item.type}
                        channelId={activeChannelId}
                        isPinned={pinnedIds.includes(item.id)}
                        onPinToggle={() => handlePinToggle(item.id)}
                        onFocusToggle={() => setFocusedId(item.id)}
                        canMuteMembers={canMuteMembers}
                        canDeafenMembers={canDeafenMembers}
                        canMoveMembers={canMoveMembers}
                      />
                    </div>
                  ))}
              </div>
            </div>
          ) : (
            /* Responsive Dynamic Grid View (Fit Together) */
            <div
              className={`grid w-full gap-3 ${getGridConfig(gridItems.length)} my-auto select-none`}
            >
              {gridItems.map((item) => (
                <div
                  key={item.id}
                  draggable
                  onDragStart={(e) => handleDragStart(e, item.user_id)}
                  onDragOver={handleDragOver}
                  onDrop={(e) => handleDrop(e, item.user_id)}
                  className="min-w-0 w-full aspect-video"
                >
                  <ParticipantTile
                    participant={item.participant}
                    type={item.type}
                    channelId={activeChannelId}
                    isPinned={pinnedIds.includes(item.id)}
                    onPinToggle={() => handlePinToggle(item.id)}
                    onFocusToggle={() => setFocusedId(item.id)}
                    canMuteMembers={canMuteMembers}
                    canDeafenMembers={canDeafenMembers}
                    canMoveMembers={canMoveMembers}
                  />
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Controls remain reachable on narrow and short viewports. */}
        <div className="col-start-1 row-start-3 min-w-0 border-t border-border-custom bg-bg-secondary px-3 py-3 flex flex-wrap justify-center items-center gap-4">
          {isCurrentCall && <VoiceControls />}
          <div className="flex items-center justify-center gap-2">
            {(
              [
                { key: "chat", Icon: MessageSquare, label: "Call chat" },
                { key: "participants", Icon: Users, label: "Participants" },
              ] as const
            ).map(({ key, Icon, label }) => (
              <button
                key={key}
                type="button"
                onClick={() => setActivePanel(activePanel === key ? null : key)}
                aria-label={label}
                title={label}
                aria-pressed={activePanel === key}
                className={`flex size-10 items-center justify-center rounded-xl border transition-colors ${activePanel === key ? "bg-surface-selected border-accent-border text-accent-text" : "bg-bg-elevated border-border-custom text-text-secondary hover:bg-surface-hover"}`}
              >
                <Icon className="size-5" />
              </button>
            ))}
            <button
              type="button"
              onClick={toggleFullscreen}
              title={isFullscreen ? "Exit fullscreen" : "Fullscreen"}
              aria-label={isFullscreen ? "Exit fullscreen" : "Fullscreen"}
              className="hidden sm:flex size-10 items-center justify-center rounded-xl border border-border-custom bg-bg-tertiary text-text-secondary hover:bg-surface-hover"
            >
              {isFullscreen ? <Minimize className="size-5" /> : <Maximize className="size-5" />}
            </button>
          </div>
        </div>
      </div>

      {/* Right Collapsible Panel (Responsive Overlay on Mobile/Tablet, Sidebar on Desktop) */}
      {activePanel && (
        <div className="col-start-1 row-start-2 min-w-0 min-h-0 relative xl:col-start-2 xl:row-start-1 xl:row-span-3 border-l border-border-custom bg-bg-secondary flex flex-col z-10 select-none">
          {/* Resize Handle (Desktop Only - lg and above) */}
          <div
            onMouseDown={startResizing}
            className="hidden xl:block absolute top-0 left-0 w-1.5 h-full cursor-col-resize hover:bg-accent/40 active:bg-accent transition-colors z-30"
          />

          {/* Panel Header */}
          <div className="flex items-center justify-between px-4 py-3 border-b border-border-custom bg-bg-tertiary/40">
            <span className="font-semibold text-sm text-text-primary flex items-center gap-2">
              {activePanel === "chat" && (
                <>
                  <MessageSquare className="h-3.5 w-3.5 text-accent-text" />
                  <span>Channel Chat</span>
                </>
              )}
              {activePanel === "participants" && (
                <>
                  <Users className="h-3.5 w-3.5 text-accent-text" />
                  <span>Active Users ({participantArray.length})</span>
                </>
              )}
            </span>
            <button
              onClick={() => setActivePanel(null)}
              aria-label="Close panel"
              className="p-1 hover:bg-bg-tertiary rounded text-text-secondary hover:text-text-primary transition-colors cursor-pointer"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          {/* Panel Content */}
          <div className="flex-1 flex flex-col min-h-0">
            {activePanel === "chat" && (
              <div className="flex-1 flex flex-col min-h-0 relative">
                {/* Messages Scroll Area */}
                <div
                  ref={scrollRef}
                  onScroll={handleScroll}
                  className="flex-1 overflow-y-auto px-4 pb-4 relative"
                  role="region"
                  aria-label="Voice channel chat messages"
                >
                  {/* Infinite Scroll Top Trigger */}
                  {hasNextPage && (
                    <div ref={observerRef} className="h-8 flex items-center justify-center py-2">
                      {isFetchingNextPage ? (
                        <Loader2 className="h-5 w-5 text-accent-text animate-spin" />
                      ) : (
                        <span className="text-[10px] text-text-muted">Load more history</span>
                      )}
                    </div>
                  )}

                  {!hasNextPage && !isChatLoading && !chatError && (
                    <ConversationStart
                      conversation={{ kind: "voice", name: channelName }}
                      empty={messages.length === 0}
                      canSend={canSendMessages}
                    />
                  )}

                  {isChatLoading ? (
                    <div className="flex-1 flex items-center justify-center h-32">
                      <Loader2 className="h-6 w-6 text-accent-text animate-spin" />
                    </div>
                  ) : chatError ? (
                    <Notice tone="error" className="mt-4">
                      Messages could not be loaded. Please try again.
                    </Notice>
                  ) : (
                    <MessageTimeline
                      messages={messages}
                      onReply={setReplyTarget}
                      onEdit={async (messageId, content) => {
                        await editMessage({ messageId, content });
                      }}
                      onDelete={async (messageId) => {
                        await deleteMessage(messageId);
                      }}
                      onAddReaction={async (messageId, emoji) => {
                        await addReaction({ messageId, emoji });
                      }}
                      onRemoveReaction={async (messageId, emoji) => {
                        await removeReaction({ messageId, emoji });
                      }}
                      canManageMessages={canManageMessages}
                      canAddReactions={canAddReactions}
                    />
                  )}
                </div>

                {/* Floating Scroll to Bottom Indicator */}
                {showScrollBottomBtn && (
                  <button
                    onClick={() => scrollToBottom("smooth")}
                    className="absolute bottom-16 right-4 bg-accent hover:bg-accent-hover text-accent-foreground rounded-full p-2 shadow-md border border-accent-border flex items-center justify-center cursor-pointer transition-transform hover:scale-105 active:scale-95 z-20"
                    title="Scroll to bottom"
                    aria-label="Scroll to bottom"
                  >
                    <ArrowDown className="h-3.5 w-3.5" />
                  </button>
                )}

                {/* Message Composer & Reply Target Bar */}
                <div className="shrink-0 bg-bg-secondary z-10 px-4 pb-3">
                  {replyTarget && (
                    <div className="bg-bg-tertiary border border-border-custom border-b-0 rounded-t px-3 py-1 flex items-center justify-between text-[10px] text-text-secondary">
                      <div className="flex items-center gap-1 truncate">
                        <span>Replying to</span>
                        <span className="font-semibold text-text-primary">
                          @{replyTarget.author.username}
                        </span>
                        <span className="truncate italic">&quot;{replyTarget.content}&quot;</span>
                      </div>
                      <button
                        onClick={() => setReplyTarget(null)}
                        className="text-text-muted hover:text-text-primary p-0.5 rounded cursor-pointer"
                        aria-label="Cancel reply"
                      >
                        ✕
                      </button>
                    </div>
                  )}
                  <div className="relative">
                    <TypingIndicator channelId={activeChannelId} />
                    <MessageComposer
                      channelId={activeChannelId}
                      placeholder="Message call chat..."
                      onSent={() => scrollToBottom("smooth")}
                      draftKey={draftKey}
                      permissions={channel?.permissions}
                      isDM={false}
                      guildId={activeGuildId || undefined}
                    />
                  </div>
                </div>
              </div>
            )}

            {activePanel === "participants" && (
              <div className="flex-1 overflow-y-auto p-3 space-y-1.5 min-h-0">
                {sortedParticipants.map((p) => (
                  <ParticipantTile
                    key={p.user_id}
                    participant={p}
                    channelId={activeChannelId}
                    compact
                    isPinned={pinnedIds.includes(`${p.user_id}-camera`)}
                    onPinToggle={() => handlePinToggle(`${p.user_id}-camera`)}
                    onFocusToggle={() => setFocusedId(`${p.user_id}-camera`)}
                    canMuteMembers={canMuteMembers}
                    canDeafenMembers={canDeafenMembers}
                    canMoveMembers={canMoveMembers}
                  />
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
