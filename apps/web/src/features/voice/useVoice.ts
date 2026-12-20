"use client";

import { logError } from "@/lib/logging";
import { useCallback, useEffect, useRef } from "react";
import {
  Room,
  setLogLevel,
  RoomEvent,
  ConnectionState,
  DisconnectReason,
  RoomOptions,
  LocalParticipant,
  RemoteParticipant,
  Participant,
  Track,
  RemoteTrack,
  RemoteAudioTrack,
  RemoteVideoTrack,
  LocalAudioTrack,
  LocalVideoTrack,
  RemoteTrackPublication,
  LocalTrackPublication,
  TrackPublication,
} from "livekit-client";
import { useChannelStore } from "../../store/channel-store";
import { useVoiceStore, VoiceParticipant } from "./voiceStore";
import { useUIStore } from "../../store/ui-store";
import { joinVoiceChannel, leaveVoiceChannel } from "../../services/api/voice";
import { getAccountSignal } from "../../lib/api";

// The SDK can log signaling URLs and connection payloads. Application
// diagnostics above the SDK use the safe metadata logger.
if (typeof window !== "undefined") setLogLevel("silent");

// ─── Room Options ──────────────────────────────────────────────────────────────
const roomOptions: RoomOptions = {
  adaptiveStream: true,
  dynacast: true,
  audioCaptureDefaults: {
    echoCancellation: true,
    noiseSuppression: true,
    autoGainControl: true,
  },
  videoCaptureDefaults: {
    resolution: { width: 1280, height: 720, frameRate: 30 },
  },
};

// ─── Hook ──────────────────────────────────────────────────────────────────────
export function useVoice() {
  const store = useVoiceStore();
  const activeChannelIdRef = useRef<string | null>(null);

  // Helper to sync local/remote participant flags to Zustand store
  const syncParticipantState = useCallback((participant: Participant, room: Room) => {
    const store = useVoiceStore.getState();
    if (store.room !== room) return;
    const userId = participant.identity;
    const self_mute = !participant.isMicrophoneEnabled;
    const video = participant.isCameraEnabled;
    const screen_share = participant.isScreenShareEnabled;

    const existing = store.participants.get(userId);
    let self_deaf = existing?.self_deaf ?? false;
    // LiveKit permissions are server-controlled. Participants can edit their own metadata.
    const server_mute = participant.permissions
      ? !participant.permissions.canPublish
      : (existing?.server_mute ?? false);
    const server_deaf = participant.permissions
      ? !participant.permissions.canSubscribe
      : (existing?.server_deaf ?? false);

    if (participant.metadata) {
      try {
        const data = JSON.parse(participant.metadata);
        if (typeof data.self_deaf === "boolean") self_deaf = data.self_deaf;
      } catch {}
    }

    // Extract tracks dynamically to ensure they are synchronized under all race conditions
    let videoTrack: RemoteVideoTrack | LocalVideoTrack | undefined = undefined;
    let screenShareTrack: RemoteVideoTrack | LocalVideoTrack | undefined = undefined;
    let audioTrack: RemoteAudioTrack | LocalAudioTrack | undefined = undefined;
    let screenShareAudioTrack: RemoteAudioTrack | LocalAudioTrack | undefined = undefined;

    participant.videoTrackPublications.forEach((pub) => {
      if (pub.track) {
        if (pub.source === Track.Source.ScreenShare) {
          screenShareTrack = pub.track as RemoteVideoTrack | LocalVideoTrack;
        } else {
          videoTrack = pub.track as RemoteVideoTrack | LocalVideoTrack;
        }
      }
    });

    participant.audioTrackPublications.forEach((pub) => {
      if (pub.track) {
        if (pub.source === Track.Source.ScreenShareAudio) {
          screenShareAudioTrack = pub.track as RemoteAudioTrack | LocalAudioTrack;
        } else {
          audioTrack = pub.track as RemoteAudioTrack | LocalAudioTrack;
        }
      }
    });

    store.setParticipant(userId, {
      self_mute,
      self_deaf,
      server_mute,
      server_deaf,
      video,
      screen_share,
      videoTrack,
      screenShareTrack,
      audioTrack,
      screenShareAudioTrack,
    });

    if (participant instanceof LocalParticipant) {
      store.setSelfState({
        user_id: userId,
        channel_id: store.activeChannelId ?? "",
        guild_id: store.activeGuildId ?? "",
        self_mute,
        self_deaf,
        server_mute,
        server_deaf,
        video,
        screen_share,
        joined_at: new Date().toISOString(),
      });
    }
  }, []);

  // ── Leave ───────────────────────────────────────────────────────────────────
  const leaveVoice = useCallback(async () => {
    const channelId = activeChannelIdRef.current;
    const room = store.room;

    activeChannelIdRef.current = null;
    room?.disconnect();
    store.clearActive();

    // Reset viewed channel if we were looking at the voice channel we're leaving
    const viewedChannelId = useChannelStore.getState().activeChannelId;
    if (viewedChannelId === channelId) {
      useChannelStore.getState().selectChannel(null);
    }

    if (channelId) {
      await leaveVoiceChannel(channelId).catch(() => {});
    }
  }, [store]);

  // ── Attach LiveKit Listeners ─────────────────────────────────────────────────
  const attachRoomListeners = useCallback(
    (room: Room, channelId: string, guildId: string) => {
      const signal = getAccountSignal();
      const isCurrentRoom = () => !signal.aborted && useVoiceStore.getState().room === room;
      room
        .on(RoomEvent.ConnectionStateChanged, (state: ConnectionState) => {
          if (!isCurrentRoom()) return;
          store.setConnectionState(state);
        })
        .on(RoomEvent.ParticipantConnected, (participant: RemoteParticipant) => {
          if (!isCurrentRoom()) return;
          const userId = participant.identity;
          store.setParticipant(userId, {
            user_id: userId,
            channel_id: channelId,
            guild_id: guildId,
            username: participant.name ?? userId,
            speaking: false,
          });
          syncParticipantState(participant, room);
        })
        .on(RoomEvent.ParticipantDisconnected, (participant: RemoteParticipant) => {
          if (!isCurrentRoom()) return;
          store.removeParticipant(participant.identity);
        })
        .on(RoomEvent.ActiveSpeakersChanged, (speakers: Participant[]) => {
          if (!isCurrentRoom()) return;
          const speakingIds = new Set(speakers.map((s) => s.identity));
          store.participants.forEach((_, userId) => {
            store.setSpeaking(userId, speakingIds.has(userId));
          });
          const localId = room.localParticipant.identity;
          store.setSpeaking(localId, speakingIds.has(localId));
        })
        .on(
          RoomEvent.TrackSubscribed,
          (track: RemoteTrack, _pub: RemoteTrackPublication, participant: RemoteParticipant) => {
            if (!isCurrentRoom()) return;
            const userId = participant.identity;
            if (track.kind === Track.Kind.Audio) {
              const latestState = useVoiceStore.getState();
              const isDeafened =
                latestState.selfState?.self_deaf || latestState.selfState?.server_deaf;
              if (
                isDeafened &&
                typeof (track as unknown as { setVolume: (v: number) => void }).setVolume ===
                  "function"
              ) {
                (track as unknown as { setVolume: (v: number) => void }).setVolume(0.0);
              }

              if (track.source === Track.Source.ScreenShareAudio) {
                store.setParticipant(userId, {
                  screenShareAudioTrack: track as RemoteAudioTrack,
                });
              } else {
                store.setParticipant(userId, {
                  audioTrack: track as RemoteAudioTrack,
                });
              }
            } else if (track.kind === Track.Kind.Video) {
              if (track.source === Track.Source.ScreenShare) {
                store.setParticipant(userId, {
                  screenShareTrack: track as RemoteVideoTrack,
                });
              } else {
                store.setParticipant(userId, {
                  videoTrack: track as RemoteVideoTrack,
                });
              }
            }
            syncParticipantState(participant, room);
          },
        )
        .on(
          RoomEvent.TrackUnsubscribed,
          (track: RemoteTrack, _pub: RemoteTrackPublication, participant: RemoteParticipant) => {
            if (!isCurrentRoom()) return;
            const userId = participant.identity;
            if (track.kind === Track.Kind.Audio) {
              if (track.source === Track.Source.ScreenShareAudio) {
                store.setParticipant(userId, { screenShareAudioTrack: undefined });
              } else {
                store.setParticipant(userId, { audioTrack: undefined });
              }
            } else if (track.kind === Track.Kind.Video) {
              if (track.source === Track.Source.ScreenShare) {
                store.setParticipant(userId, { screenShareTrack: undefined });
              } else {
                store.setParticipant(userId, { videoTrack: undefined });
              }
            }
            syncParticipantState(participant, room);
          },
        )
        .on(RoomEvent.LocalTrackPublished, (pub: LocalTrackPublication) => {
          if (!isCurrentRoom()) return;
          const local = room.localParticipant;
          const track = pub.track;
          if (!track) return;
          const update: Partial<VoiceParticipant> = {
            user_id: local.identity,
            username: local.name ?? local.identity,
            video: local.isCameraEnabled,
            screen_share: local.isScreenShareEnabled,
          };
          if (track.kind === Track.Kind.Audio) {
            update.audioTrack = track as LocalAudioTrack;
          } else if (track.kind === Track.Kind.Video) {
            if (track.source === Track.Source.ScreenShare) {
              update.screenShareTrack = track as LocalVideoTrack;
            } else {
              update.videoTrack = track as LocalVideoTrack;
            }
          }
          store.setParticipant(local.identity, update);
          syncParticipantState(local, room);
        })
        .on(RoomEvent.LocalTrackUnpublished, (pub: LocalTrackPublication) => {
          if (!isCurrentRoom()) return;
          const local = room.localParticipant;
          const update: Partial<VoiceParticipant> = {};
          if (pub.kind === Track.Kind.Audio) {
            update.audioTrack = undefined;
          } else if (pub.kind === Track.Kind.Video) {
            if (pub.source === Track.Source.ScreenShare) {
              update.screenShareTrack = undefined;
            } else {
              update.videoTrack = undefined;
            }
          }
          store.setParticipant(local.identity, update);
          syncParticipantState(local, room);
        })
        .on(RoomEvent.TrackMuted, (_pub: TrackPublication, participant: Participant) => {
          if (!isCurrentRoom()) return;
          syncParticipantState(participant, room);
        })
        .on(RoomEvent.TrackUnmuted, (_pub: TrackPublication, participant: Participant) => {
          if (!isCurrentRoom()) return;
          syncParticipantState(participant, room);
        })
        .on(
          RoomEvent.ParticipantMetadataChanged,
          (_prev: string | undefined, participant: Participant) => {
            if (!isCurrentRoom()) return;
            syncParticipantState(participant, room);
          },
        )
        .on(RoomEvent.ParticipantPermissionsChanged, (_previous, participant) => {
          if (!isCurrentRoom()) return;
          syncParticipantState(participant, room);
        })
        .on(RoomEvent.Disconnected, (reason?: DisconnectReason) => {
          if (!isCurrentRoom()) return;
          store.setConnectionState(ConnectionState.Disconnected);
          if (reason === DisconnectReason.PARTICIPANT_REMOVED) {
            console.warn("[Voice] Ejected from the voice channel by a moderator.");
            useUIStore
              .getState()
              .showToast("Ejected from the voice channel by a moderator.", "error");
          }
          leaveVoice();
        });
    },
    [store, syncParticipantState, leaveVoice],
  );

  // ── Join ────────────────────────────────────────────────────────────────────
  const joinVoice = useCallback(
    async (guildId: string, channelId: string) => {
      const signal = getAccountSignal();
      if (store.room) {
        await leaveVoice();
      }
      if (signal.aborted) return;

      // 1. Obtain LiveKit token from backend
      const { livekit_url, token } = await joinVoiceChannel(channelId);
      if (signal.aborted) return;

      // 2. Create room
      const room = new Room(roomOptions);
      store.setRoom(room);
      store.setActive(guildId, channelId);
      activeChannelIdRef.current = channelId;

      // 3. Attach event listeners before connecting
      attachRoomListeners(room, channelId, guildId);

      // 4. Connect
      try {
        await room.connect(livekit_url, token);
      } catch (error) {
        if (signal.aborted) {
          await room.disconnect().catch(() => {});
          return;
        }
        throw error;
      }
      if (signal.aborted || useVoiceStore.getState().room !== room) {
        await room.disconnect().catch(() => {});
        return;
      }

      // 5. Initial local participant sync
      syncParticipantState(room.localParticipant, room);
    },
    [store, syncParticipantState, leaveVoice, attachRoomListeners],
  );

  // ── Toggle Mic ──────────────────────────────────────────────────────────────
  const toggleMute = useCallback(async () => {
    const { room, selfState } = store;
    if (!room) return;

    // Block self-unmute if server-muted
    if (selfState?.server_mute && selfState.self_mute) {
      console.warn("[Voice] Cannot unmute: server-muted");
      return;
    }

    try {
      if (
        typeof navigator === "undefined" ||
        !navigator.mediaDevices ||
        typeof navigator.mediaDevices.getUserMedia !== "function"
      ) {
        useUIStore
          .getState()
          .showToast(
            "Microphone access is not supported in this browser or non-secure HTTP context.",
            "error",
          );
        return;
      }
      const isMuted = room.localParticipant.isMicrophoneEnabled === false;
      await room.localParticipant.setMicrophoneEnabled(isMuted);
    } catch (err) {
      logError("[Voice] Failed to toggle microphone:", err);
      useUIStore.getState().showToast("Failed to access microphone.", "error");
    } finally {
      syncParticipantState(room.localParticipant, room);
    }
  }, [store, syncParticipantState]);

  // ── Toggle Deafen ───────────────────────────────────────────────────────────
  const toggleDeafen = useCallback(async () => {
    const { room, selfState, participants } = store;
    if (!room) return;

    if (selfState?.server_deaf && selfState.self_deaf) {
      console.warn("[Voice] Cannot undeafen: server-deafened");
      return;
    }

    const isDeafened = selfState?.self_deaf ?? false;
    const nextDeaf = !isDeafened;

    // Local WebRTC: mute remote audio elements for this client
    participants.forEach((p) => {
      if (p.audioTrack && p.audioTrack instanceof RemoteAudioTrack) {
        p.audioTrack.setVolume(nextDeaf ? 0.0 : 1.0);
      }
    });

    try {
      // Update metadata on LiveKit so other participants & backend webhooks are notified
      await room.localParticipant.setMetadata(JSON.stringify({ self_deaf: nextDeaf }));
    } catch (err) {
      logError("[Voice] Failed to update deafen metadata:", err);
    } finally {
      syncParticipantState(room.localParticipant, room);
    }
  }, [store, syncParticipantState]);

  // ── Toggle Camera ───────────────────────────────────────────────────────────
  const toggleVideo = useCallback(async () => {
    const { room } = store;
    if (!room) return;

    try {
      if (
        typeof navigator === "undefined" ||
        !navigator.mediaDevices ||
        typeof navigator.mediaDevices.getUserMedia !== "function"
      ) {
        useUIStore
          .getState()
          .showToast(
            "Camera access is not supported in this browser or non-secure HTTP context.",
            "error",
          );
        return;
      }
      const isEnabled = room.localParticipant.isCameraEnabled;
      await room.localParticipant.setCameraEnabled(!isEnabled);
    } catch (err) {
      logError("[Voice] Failed to toggle camera:", err);
      useUIStore.getState().showToast("Failed to access camera.", "error");
    } finally {
      syncParticipantState(room.localParticipant, room);
    }
  }, [store, syncParticipantState]);

  // ── Toggle Screen Share ─────────────────────────────────────────────────────
  const toggleScreenShare = useCallback(async () => {
    const { room } = store;
    if (!room) return;

    try {
      if (
        typeof navigator === "undefined" ||
        !navigator.mediaDevices ||
        typeof navigator.mediaDevices.getDisplayMedia !== "function"
      ) {
        useUIStore
          .getState()
          .showToast(
            "Screen sharing is not supported in this browser or non-secure HTTP context.",
            "error",
          );
        return;
      }
      const isSharing = room.localParticipant.isScreenShareEnabled;
      await room.localParticipant.setScreenShareEnabled(!isSharing, { audio: true });
    } catch (err) {
      logError("[Voice] Failed to toggle screen share:", err);
      useUIStore.getState().showToast("Failed to toggle screen share.", "error");
    } finally {
      syncParticipantState(room.localParticipant, room);
    }
  }, [store, syncParticipantState]);

  // Reactively synchronize local hardware states (microphone) with backend/Zustand states (selfState)
  useEffect(() => {
    const room = store.room;
    if (!room || !store.selfState) return;

    const selfMuted = store.selfState.self_mute || store.selfState.server_mute;
    const isMicEnabled = room.localParticipant.isMicrophoneEnabled;

    if (selfMuted && isMicEnabled) {
      room.localParticipant.setMicrophoneEnabled(false).catch((err) => {
        logError("[Voice] Failed to auto-disable microphone:", err);
      });
    } else if (!selfMuted && !isMicEnabled) {
      room.localParticipant.setMicrophoneEnabled(true).catch((err) => {
        logError("[Voice] Failed to auto-enable microphone:", err);
      });
    }
  }, [store.room, store.selfState]);

  return {
    room: store.room,
    connectionState: store.connectionState,
    activeChannelId: store.activeChannelId,
    participants: store.participants,
    selfState: store.selfState,

    joinVoice,
    leaveVoice,
    toggleMute,
    toggleDeafen,
    toggleVideo,
    toggleScreenShare,
  };
}
