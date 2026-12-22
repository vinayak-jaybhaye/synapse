"use client";

import { logError } from "@/lib/logging";
import React, { useEffect } from "react";
import { useVoiceStore } from "../../features/voice/voiceStore";
import ParticipantTile from "./ParticipantTile";
import { getChannelVoiceStates } from "../../services/api/voice";

interface VoiceParticipantsListProps {
  channelId: string;
}

/**
 * Compact inline list of voice participants shown under a voice channel in the sidebar.
 * Shows compact avatar tiles with speaking indicators.
 */
export default function VoiceParticipantsList({ channelId }: VoiceParticipantsListProps) {
  const participants = useVoiceStore((s) => s.participants);
  const setParticipant = useVoiceStore((s) => s.setParticipant);

  useEffect(() => {
    let active = true;
    const before = useVoiceStore.getState().participants;
    getChannelVoiceStates(channelId)
      .then((states) => {
        if (!active) return;
        const current = useVoiceStore.getState();
        // A slow REST response must not overwrite newer gateway or SDK events.
        if (current.activeChannelId === channelId && current.room) return;
        const fetched = new Set((states ?? []).map((state) => state.user_id));
        for (const state of states ?? []) {
          if (current.participants.get(state.user_id) === before.get(state.user_id)) {
            setParticipant(state.user_id, state);
          }
        }
        for (const [id, participant] of before) {
          if (
            participant.channel_id === channelId &&
            !fetched.has(id) &&
            current.participants.get(id) === participant
          ) {
            current.removeParticipant(id);
          }
        }
      })
      .catch((err) => {
        logError("Failed to fetch initial voice states", err);
      });

    return () => {
      active = false;
    };
  }, [channelId, setParticipant]);

  const channelParticipants = Array.from(participants.values()).filter(
    (p) => p.channel_id === channelId,
  );

  if (channelParticipants.length === 0) return null;

  return (
    <div className="mt-0.5 ml-2 space-y-0.5">
      {channelParticipants.map((p) => (
        <ParticipantTile key={p.user_id} participant={p} channelId={channelId} compact />
      ))}
    </div>
  );
}
