"use client";

import { useEffect, useRef, useState } from "react";
import { RemoteAudioTrack, RoomEvent } from "livekit-client";
import { useVoiceStore } from "../../features/voice/voiceStore";
import { useAuthStore } from "../../store/auth-store";
import { useUIStore } from "../../store/ui-store";
import { Volume2 } from "lucide-react";

function AudioTrack({ track, muted }: { track: RemoteAudioTrack; muted: boolean }) {
  const ref = useRef<HTMLAudioElement>(null);
  useEffect(() => {
    const element = ref.current;
    if (!element) return;
    track.attach(element);
    return () => {
      track.detach(element);
    };
  }, [track]);
  useEffect(() => {
    track.setVolume(muted ? 0 : 1);
  }, [track, muted]);
  return <audio ref={ref} autoPlay muted={muted} />;
}

/** Audio belongs to the session, independent of the currently visible channel. */
export default function VoiceAudio() {
  const room = useVoiceStore((s) => s.room);
  const channelId = useVoiceStore((s) => s.activeChannelId);
  const participants = useVoiceStore((s) => s.participants);
  const selfState = useVoiceStore((s) => s.selfState);
  const transition = useVoiceStore((s) => s.transition);
  const userId = useAuthStore((s) => s.user?.id);
  const [blockedRoom, setBlockedRoom] = useState<typeof room>(null);

  useEffect(() => {
    if (!room) return;
    const update = () => setBlockedRoom(room.canPlaybackAudio ? null : room);
    room.on(RoomEvent.AudioPlaybackStatusChanged, update);
    return () => {
      room.off(RoomEvent.AudioPlaybackStatusChanged, update);
    };
  }, [room]);

  if (!room || transition === "leaving") return null;
  const muted = !!(selfState?.self_deaf || selfState?.server_deaf);
  return (
    <>
      {Array.from(participants.values())
        .filter(
          (p) =>
            p.channel_id === channelId &&
            p.user_id !== userId &&
            room.remoteParticipants.has(p.user_id),
        )
        .flatMap((p) =>
          [p.audioTrack, p.screenShareAudioTrack]
            .filter((track): track is RemoteAudioTrack => track instanceof RemoteAudioTrack)
            .map((track) => (
              <AudioTrack key={`${p.user_id}-${track.source}`} track={track} muted={muted} />
            )),
        )}
      {blockedRoom === room && (
        <button
          type="button"
          onClick={() =>
            room
              .startAudio()
              .catch(() =>
                useUIStore
                  .getState()
                  .showToast("Audio playback is blocked. Try enabling sound again.", "error"),
              )
          }
          className="fixed top-3 left-1/2 -translate-x-1/2 z-[60] flex items-center gap-2 rounded-xl bg-accent px-4 py-2.5 text-accent-foreground shadow-lg text-sm font-semibold"
        >
          <Volume2 className="size-4" /> Enable call audio
        </button>
      )}
    </>
  );
}
