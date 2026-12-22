"use client";

import { useVoiceStore } from "../../features/voice/voiceStore";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import VoiceConnection from "./VoiceConnection";

export default function VoiceFloatingOverlay() {
  const voiceChannelId = useVoiceStore((s) => s.activeChannelId);
  const voiceGuildId = useVoiceStore((s) => s.activeGuildId);
  const viewedChannelId = useChannelStore((s) => s.activeChannelId);
  const viewedGuildId = useGuildStore((s) => s.activeGuildId);
  if (!voiceChannelId || (viewedChannelId === voiceChannelId && viewedGuildId === voiceGuildId))
    return null;

  return (
    <aside className="shrink-0 z-20 bg-bg-secondary">
      <VoiceConnection />
    </aside>
  );
}
