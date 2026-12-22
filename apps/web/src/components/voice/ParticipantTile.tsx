"use client";

import { logError } from "@/lib/logging";
import React, { useEffect, useState, useCallback } from "react";
import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import {
  Mic,
  MicOff,
  Headphones,
  HeadphoneOff,
  Video,
  Monitor,
  UserX,
  Pin,
  PinOff,
  Signal,
  SignalHigh,
  SignalMedium,
  MoreHorizontal,
  Maximize2,
  Minimize2,
  Loader2,
} from "lucide-react";
import { ConnectionQuality } from "livekit-client";
import { VoiceParticipant } from "../../features/voice/types";
import Avatar from "../ui/Avatar";
import { IconButton } from "../ui/Button";
import { cn } from "../../lib/utils";
import { useUIStore } from "../../store/ui-store";
import { modServerMute, modServerDeafen, modDisconnect } from "../../services/api/voice";
import { useAuthStore } from "../../store/auth-store";
import { useVoiceStore } from "../../features/voice/voiceStore";
import { useMembers } from "../../services/query/useMembers";
import { useRoles } from "../../services/query/useRoles";
import { useGuilds } from "../../services/query/useGuilds";

interface ParticipantTileProps {
  participant: VoiceParticipant;
  channelId: string;
  canModerate?: boolean;
  canMuteMembers?: boolean;
  canDeafenMembers?: boolean;
  canMoveMembers?: boolean;
  compact?: boolean;
  isFocused?: boolean;
  onFocusToggle?: () => void;
  isPinned?: boolean;
  onPinToggle?: () => void;
  type?: "camera" | "screenshare";
}

export default function ParticipantTile({
  participant,
  channelId,
  canMuteMembers = false,
  canDeafenMembers = false,
  canMoveMembers = false,
  compact = false,
  isFocused = false,
  onFocusToggle,
  isPinned = false,
  onPinToggle,
  type = "camera",
}: ParticipantTileProps) {
  const { user } = useAuthStore();
  const room = useVoiceStore((s) => (s.activeChannelId === channelId ? s.room : null));
  const isSelf = participant.user_id === String(user?.id);
  const [connectionQuality, setConnectionQuality] = useState<ConnectionQuality>(() => {
    if (!room) return ConnectionQuality.Unknown;
    const p = isSelf ? room.localParticipant : room.remoteParticipants.get(participant.user_id);
    return p ? p.connectionQuality : ConnectionQuality.Unknown;
  });

  // Track participant connection quality updates
  useEffect(() => {
    if (!room) return;
    const p = isSelf ? room.localParticipant : room.remoteParticipants.get(participant.user_id);
    if (!p) return;

    const handleQualityChange = (quality: ConnectionQuality) => {
      setConnectionQuality(quality);
    };

    p.on("connectionQualityChanged", handleQualityChange);
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setConnectionQuality(p.connectionQuality);
    return () => {
      p.off("connectionQualityChanged", handleQualityChange);
    };
  }, [room, participant.user_id, isSelf]);

  const track = type === "screenshare" ? participant.screenShareTrack : participant.videoTrack;
  const isVideoActive = type === "screenshare" ? !!track : !!track && participant.video;
  const videoRef = useCallback(
    (element: HTMLVideoElement | null) => {
      if (!element || !track) return;
      track.attach(element);
      return () => {
        track.detach(element);
      };
    },
    [track],
  );

  const hasVideo = !!participant.videoTrack && participant.video;
  const { activeGuildId } = useVoiceStore();
  const guildId = participant.guild_id || activeGuildId;
  const { members } = useMembers(guildId || undefined);

  const member = React.useMemo(() => {
    return members.find((m) => m.user_id === participant.user_id);
  }, [members, participant.user_id]);

  const rawDisplayName =
    member?.display_name ||
    member?.nickname ||
    participant.display_name ||
    participant.username ||
    participant.user_id;

  const displayName = rawDisplayName + (type === "screenshare" ? " (Screen Share)" : "");
  const avatarKey = member?.avatar_key || participant.avatar_key;

  const { roles: allRoles } = useRoles(guildId || undefined);
  const { guilds } = useGuilds();
  const activeGuild = guilds.find((g) => g.id === guildId);
  const guildOwnerId = activeGuild?.owner_id;

  const currentUserId = String(user?.id);
  const requesterIsOwner = currentUserId === guildOwnerId;
  const targetIsOwner = participant.user_id === guildOwnerId;

  const currentMember = React.useMemo(() => {
    return members.find((m) => m.user_id === currentUserId);
  }, [members, currentUserId]);

  const targetMember = member;

  const getHighestRolePosition = useCallback(
    (roleIds: string[]) => {
      if (!roleIds || roleIds.length === 0) return -1;
      let maxPos = -1;
      for (const roleId of roleIds) {
        const r = allRoles.find((role) => role.id === roleId);
        if (r && r.position > maxPos) {
          maxPos = r.position;
        }
      }
      return maxPos;
    },
    [allRoles],
  );

  const requesterHighestRolePos = React.useMemo(() => {
    return getHighestRolePosition(currentMember?.roles || []);
  }, [currentMember?.roles, getHighestRolePosition]);

  const targetHighestRolePos = React.useMemo(() => {
    return getHighestRolePosition(targetMember?.roles || []);
  }, [targetMember?.roles, getHighestRolePosition]);

  const canManageTarget = React.useMemo(() => {
    return (
      requesterIsOwner ||
      (requesterHighestRolePos > targetHighestRolePos &&
        !targetIsOwner &&
        currentUserId !== participant.user_id)
    );
  }, [
    requesterIsOwner,
    requesterHighestRolePos,
    targetHighestRolePos,
    targetIsOwner,
    currentUserId,
    participant.user_id,
  ]);

  const [moderationPending, setModerationPending] = useState(false);
  const moderate = async (action: () => Promise<void>) => {
    if (moderationPending) return;
    setModerationPending(true);
    try {
      await action();
    } catch (error) {
      logError("[Voice] Moderation failed", error, "warn");
      useUIStore.getState().showToast("Could not update participant. Try again.", "error");
    } finally {
      setModerationPending(false);
    }
  };

  const muted = participant.self_mute || participant.server_mute;
  const deafened = participant.self_deaf || participant.server_deaf;
  const speaking = participant.speaking && !muted && type === "camera";
  const status =
    type === "screenshare"
      ? "Sharing screen"
      : speaking
        ? "Speaking"
        : muted
          ? "Muted"
          : hasVideo
            ? "Camera on"
            : "In voice";
  const quality =
    connectionQuality === ConnectionQuality.Excellent
      ? { Icon: Signal, label: "Excellent", color: "text-success" }
      : connectionQuality === ConnectionQuality.Good
        ? { Icon: SignalHigh, label: "Good", color: "text-success" }
        : connectionQuality === ConnectionQuality.Poor
          ? { Icon: SignalMedium, label: "Poor", color: "text-warning" }
          : { Icon: Signal, label: "Unknown", color: "text-text-muted" };
  const QualityIcon = quality.Icon;
  const showModeration =
    type === "camera" &&
    !isSelf &&
    canManageTarget &&
    (canMuteMembers || canDeafenMembers || canMoveMembers);
  const qualityBadge = room && (
    <span title={`Connection: ${quality.label}`} aria-label={`Connection: ${quality.label}`}>
      <QualityIcon className={cn("size-4", quality.color)} />
    </span>
  );

  const statusIcons = type === "camera" && (
    <div className="flex shrink-0 items-center gap-1.5">
      {muted && (
        <MicOff
          className={cn("size-4", participant.server_mute ? "text-destructive" : "text-text-muted")}
          aria-label="Microphone muted"
        />
      )}
      {deafened && <HeadphoneOff className="size-4 text-text-muted" aria-label="Deafened" />}
      {hasVideo && <Video className="size-4 text-accent-text" aria-label="Camera on" />}
    </div>
  );

  const moderationMenu = showModeration && (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <IconButton
          label={`Manage ${rawDisplayName}`}
          disabled={moderationPending}
          className="size-8"
          onClick={(event) => event.stopPropagation()}
        >
          {moderationPending ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <MoreHorizontal className="size-5" />
          )}
        </IconButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={5}
          className="ui-menu"
          onClick={(event) => event.stopPropagation()}
        >
          {canMuteMembers && (
            <DropdownMenu.Item
              className="ui-menu-item"
              onSelect={() =>
                void moderate(() =>
                  modServerMute(channelId, participant.user_id, !participant.server_mute),
                )
              }
            >
              {participant.server_mute ? <Mic className="size-4" /> : <MicOff className="size-4" />}
              {participant.server_mute ? "Remove server mute" : "Server mute"}
            </DropdownMenu.Item>
          )}
          {canDeafenMembers && (
            <DropdownMenu.Item
              className="ui-menu-item"
              onSelect={() =>
                void moderate(() =>
                  modServerDeafen(channelId, participant.user_id, !participant.server_deaf),
                )
              }
            >
              {participant.server_deaf ? (
                <Headphones className="size-4" />
              ) : (
                <HeadphoneOff className="size-4" />
              )}
              {participant.server_deaf ? "Remove server deafen" : "Server deafen"}
            </DropdownMenu.Item>
          )}
          {canMoveMembers && (
            <DropdownMenu.Item
              className="ui-menu-item text-destructive"
              onSelect={() => void moderate(() => modDisconnect(channelId, participant.user_id))}
            >
              <UserX className="size-4" />
              Disconnect participant
            </DropdownMenu.Item>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );

  const pinButton = onPinToggle && (
    <IconButton
      label={isPinned ? "Unpin participant" : "Pin participant"}
      aria-pressed={isPinned}
      className="size-8"
      onClick={(event) => {
        event.stopPropagation();
        onPinToggle();
      }}
    >
      {isPinned ? <PinOff className="size-4" /> : <Pin className="size-4" />}
    </IconButton>
  );
  const focusButton = onFocusToggle && (
    <IconButton
      label={isFocused ? "Restore to grid" : "Focus participant"}
      aria-pressed={isFocused}
      className="size-8"
      onClick={(event) => {
        event.stopPropagation();
        onFocusToggle();
      }}
    >
      {isFocused ? <Minimize2 className="size-4" /> : <Maximize2 className="size-4" />}
    </IconButton>
  );

  if (compact)
    return (
      <div
        className={cn(
          "flex min-h-11 items-center gap-2 rounded-lg pl-2 pr-1 py-1.5",
          isFocused && "bg-surface-selected",
        )}
      >
        <Avatar
          id={participant.user_id}
          name={rawDisplayName}
          mediaKey={avatarKey}
          className={cn(
            "size-8",
            speaking && "ring-2 ring-success ring-offset-2 ring-offset-bg-elevated",
          )}
        />
        <div className="min-w-0 flex-1">
          {onFocusToggle ? (
            <button
              type="button"
              onClick={onFocusToggle}
              className="block max-w-full truncate text-left text-sm font-medium hover:underline"
            >
              {displayName}
              {isSelf && " (you)"}
            </button>
          ) : (
            <p className="truncate text-sm font-medium">
              {displayName}
              {isSelf && " (you)"}
            </p>
          )}
          <p className={cn("truncate text-xs", speaking ? "text-success" : "text-text-muted")}>
            {status}
          </p>
        </div>
        {statusIcons}
        {qualityBadge}
        {pinButton}
        {moderationMenu}
      </div>
    );

  return (
    <article
      className={cn(
        "relative isolate flex h-full min-h-0 w-full flex-col items-center justify-center overflow-hidden rounded-2xl border bg-bg-elevated transition-colors",
        speaking
          ? "border-success ring-1 ring-success"
          : isFocused
            ? "border-accent-border"
            : "border-border-custom",
        isVideoActive && "bg-black",
      )}
      aria-label={`${displayName}, ${status}`}
    >
      {isVideoActive ? (
        <video
          ref={videoRef}
          autoPlay
          muted
          playsInline
          className="absolute inset-0 size-full object-contain"
        />
      ) : (
        <div className="flex min-w-0 max-w-full flex-col items-center gap-3 px-5 text-center">
          {type === "screenshare" ? (
            <div className="flex size-16 items-center justify-center rounded-xl bg-surface-selected text-accent-text">
              <Monitor className="size-8" />
            </div>
          ) : (
            <Avatar
              id={participant.user_id}
              name={rawDisplayName}
              mediaKey={avatarKey}
              className={cn(
                "size-16 sm:size-20 [&>span]:text-2xl sm:[&>span]:text-3xl",
                speaking && "ring-2 ring-success ring-offset-4 ring-offset-bg-elevated",
              )}
            />
          )}
          <div className="max-w-full">
            <p className="truncate text-base font-semibold tracking-tight">
              {rawDisplayName}
              {isSelf && <span className="ml-1.5 text-xs font-medium text-text-muted">You</span>}
            </p>
            <p className={cn("mt-0.5 text-xs", speaking ? "text-success" : "text-text-muted")}>
              {status}
            </p>
          </div>
        </div>
      )}
      <div
        className={cn(
          "absolute inset-x-2 top-2 z-10 flex items-start justify-between gap-1",
          isVideoActive && "text-on-media",
        )}
      >
        <div className="flex items-center gap-1.5 rounded-lg bg-bg-elevated/90 px-2 py-1.5 text-xs text-text-muted">
          {qualityBadge}
          {type === "screenshare" && (
            <span className="font-medium text-accent-text">Screen share</span>
          )}
          {speaking && <span className="size-2 rounded-full bg-success" />}
        </div>
        {(pinButton || focusButton || moderationMenu) && (
          <div className="flex shrink-0 items-center rounded-lg border border-border-custom bg-bg-elevated/95 p-0.5">
            {pinButton}
            {focusButton}
            {moderationMenu}
          </div>
        )}
      </div>
      <div className="absolute inset-x-2 bottom-2 flex items-end justify-between gap-2">
        {isVideoActive ? (
          <span className="min-w-0 truncate rounded-lg bg-bg-elevated/95 px-2.5 py-1 text-xs font-medium text-text-primary">
            {displayName}
            {isSelf && " (you)"}
          </span>
        ) : (
          <span />
        )}
        {(muted || deafened) && (
          <div className="rounded-lg bg-bg-elevated/95 px-2 py-1">{statusIcons}</div>
        )}
      </div>
    </article>
  );
}
