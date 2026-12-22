"use client";

import { ArrowLeft, Lock, MicOff, Phone, VideoOff, Volume2 } from "lucide-react";
import { useVoice } from "../../features/voice/useVoice";
import { useVoiceStore, type VoiceParticipant } from "../../features/voice/voiceStore";
import { useChannelPermissions } from "../../hooks/usePermissions";
import { useChannels } from "../../services/query/useChannels";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import { Button } from "../ui/Button";
import Notice from "../ui/Notice";
import ParticipantTile from "./ParticipantTile";

interface VoicePreviewProps {
  guildId: string | null;
  channelId: string;
  channelName: string;
  canConnect: boolean;
  participants: VoiceParticipant[];
}

export default function VoicePreview({
  guildId,
  channelId,
  channelName,
  canConnect,
  participants,
}: VoicePreviewProps) {
  const { activeChannelId, transition, joinVoice } = useVoice();
  const activeGuildId = useVoiceStore((state) => state.activeGuildId);
  const failure = useVoiceStore((state) =>
    state.joinFailure?.channelId === channelId ? state.joinFailure : null,
  );
  const previous = failure?.previous;
  const otherGuildId = activeGuildId ?? previous?.guildId;
  const otherId = activeChannelId ?? previous?.channelId;
  const { channels } = useChannels(otherGuildId);
  const other = channels.find((channel) => channel.id === otherId && channel.type === 1);
  const { canConnect: canRejoin, canViewChannel } = useChannelPermissions(other?.permissions);
  const otherName = other?.name || "your call";
  const switching = !!activeChannelId;

  function openOtherRoom() {
    if (!otherGuildId || !otherId) return;
    useGuildStore.getState().selectGuild(otherGuildId);
    useChannelStore.getState().selectChannel(otherId);
  }

  return (
    <section className="m-auto flex w-full max-w-md flex-col items-center gap-4 py-4 text-center">
      <div className="flex size-16 items-center justify-center rounded-2xl bg-surface-selected text-accent-text">
        <Volume2 className="size-8" />
      </div>
      <div className="w-full space-y-1">
        <h2 className="break-words text-xl font-semibold">{channelName}</h2>
        <p className="text-sm text-text-secondary">
          {participants.length ? `${participants.length} in voice` : "No one is in voice yet"}
        </p>
      </div>
      {participants.length > 0 && (
        <div className="w-full max-w-xs space-y-1 text-left">
          {participants.slice(0, 4).map((participant) => (
            <ParticipantTile
              key={participant.user_id}
              participant={participant}
              channelId={channelId}
              compact
            />
          ))}
          {participants.length > 4 && (
            <p className="text-center text-xs text-text-muted">+{participants.length - 4} more</p>
          )}
        </div>
      )}
      {failure && (
        <Notice tone="error" className="text-left">
          {previous && "You left the previous call. "}
          {failure.message}
        </Notice>
      )}
      {canConnect ? (
        <div className="space-y-3">
          <p className="flex flex-wrap justify-center gap-x-4 gap-y-1 text-xs text-text-secondary">
            <span className="inline-flex items-center gap-1.5">
              <MicOff className="size-4" />
              Join muted
            </span>
            <span className="inline-flex items-center gap-1.5">
              <VideoOff className="size-4" />
              Camera off
            </span>
          </p>
          {switching && (
            <p className="break-words text-sm text-text-secondary" role="status">
              {transition === "leaving"
                ? `Leaving ${otherName}…`
                : transition === "joining"
                  ? `Joining ${otherName}…`
                  : `You’re in ${otherName}. Switching will leave that call.`}
            </p>
          )}
        </div>
      ) : (
        <p className="flex items-center gap-2 text-sm text-text-secondary">
          <Lock className="size-4 shrink-0" />
          You don’t have permission to join this voice channel.
        </p>
      )}
      <div className="flex w-full flex-wrap justify-center gap-2">
        {canConnect && (
          <Button
            variant="primary"
            className="max-w-full py-2"
            disabled={!guildId || !!transition}
            onClick={() => guildId && void joinVoice(guildId, channelId, activeChannelId)}
          >
            <Phone className="size-4 shrink-0" />
            <span className="min-w-0 break-words">
              {switching
                ? `Switch to ${channelName}`
                : failure
                  ? `Retry ${channelName}`
                  : "Join voice"}
            </span>
          </Button>
        )}
        {switching ? (
          <Button className="max-w-full py-2" onClick={openOtherRoom}>
            <ArrowLeft className="size-4 shrink-0" />
            <span className="min-w-0 break-words">Return to {otherName}</span>
          </Button>
        ) : (
          previous &&
          other &&
          canViewChannel &&
          canRejoin && (
            <Button
              className="max-w-full py-2"
              disabled={!!transition}
              onClick={() => {
                openOtherRoom();
                void joinVoice(previous.guildId, previous.channelId, null);
              }}
            >
              <span className="min-w-0 break-words">Rejoin {other.name}</span>
            </Button>
          )
        )}
      </div>
    </section>
  );
}
