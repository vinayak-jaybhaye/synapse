"use client";

import { ArrowUpRight, Shield } from "lucide-react";
import { useVoiceStore } from "../../features/voice/voiceStore";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import { useChannels } from "../../services/query/useChannels";
import { useUIStore } from "../../store/ui-store";
import VoiceControls, { VoiceStatus } from "./VoiceControls";

export default function VoiceConnection() {
  const guildId = useVoiceStore((s) => s.activeGuildId);
  const channelId = useVoiceStore((s) => s.activeChannelId);
  const selfState = useVoiceStore((s) => s.selfState);
  const { channels } = useChannels(guildId || undefined);
  const channel = channels.find((item) => item.id === channelId);

  if (!guildId || !channelId) return null;

  const openCall = () => {
    useGuildStore.getState().selectGuild(guildId);
    useChannelStore.getState().selectChannel(channelId);
    useUIStore.getState().setMobileChannelsOpen(false);
  };

  return (
    <section
      aria-label="Voice connection"
      className="shrink-0 border-t border-border-custom bg-bg-secondary px-2.5 py-3"
    >
      <div className="ui-card p-3">
        <button
          type="button"
          onClick={openCall}
          className="flex w-full items-center justify-between gap-2 rounded-lg text-left hover:bg-surface-hover"
        >
          <div className="min-w-0">
            <VoiceStatus />
            <div className="truncate text-sm font-semibold text-text-primary">
              {channel?.name || "Voice channel"}
            </div>
          </div>
          <ArrowUpRight className="size-4 shrink-0 text-text-secondary" />
        </button>
        {(selfState?.server_mute || selfState?.server_deaf) && (
          <div className="mt-2 flex items-center gap-1.5 text-xxs text-warning">
            <Shield className="size-3.5" /> Server media restrictions apply
          </div>
        )}
        <div className="mt-3">
          <VoiceControls compact />
        </div>
      </div>
    </section>
  );
}
