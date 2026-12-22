"use client";

import { logError } from "@/lib/logging";
import { useCallback } from "react";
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
import { useVoiceStore, VoiceParticipant, VoiceControl } from "./voiceStore";
import { useUIStore } from "../../store/ui-store";
import { joinVoiceChannel, leaveVoiceChannel } from "../../services/api/voice";
import { getAccountSignal, normalizeError } from "../../lib/api";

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

  // Helper to sync local/remote participant flags to Zustand store
  const syncParticipantState = useCallback((participant: Participant, room: Room) => {
    const store = useVoiceStore.getState();
    if (store.room !== room) return;
    const userId = participant.identity;
    const self_mute = !participant.isMicrophoneEnabled;
    const video = participant.isCameraEnabled;
    const screen_share = participant.isScreenShareEnabled;

    const existing = store.participants.get(userId);
    let self_deaf = existing?.channel_id === store.activeChannelId ? existing.self_deaf : false;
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
      channel_id: store.activeChannelId ?? "",
      guild_id: store.activeGuildId ?? "",
      username: participant.name ?? existing?.username ?? userId,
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

  // All surfaces operate on the same session, including a pending token request.
  const leaveVoice = useCallback(async () => {
    const current = useVoiceStore.getState();
    const { room, activeChannelId, transition } = current;
    if (!room || !activeChannelId || transition === "leaving") return;
    current.setTransition("leaving");
    const signal = getAccountSignal();
    await room.disconnect().catch(() => {});
    // The join operation owns cleanup of any token it is still requesting.
    if (transition === "joining") return;
    try {
      if (!signal.aborted) await leaveVoiceChannel(activeChannelId);
    } catch (error) {
      if (!signal.aborted) {
        logError("[Voice] Failed to leave channel:", error);
        useUIStore
          .getState()
          .showToast("Disconnected locally. Could not confirm departure.", "error");
      }
    } finally {
      if (useVoiceStore.getState().room === room) useVoiceStore.getState().endSession();
    }
  }, []);

  // ── Attach LiveKit Listeners ─────────────────────────────────────────────────
  const attachRoomListeners = useCallback(
    (room: Room, channelId: string, guildId: string) => {
      const signal = getAccountSignal();
      const isCurrentRoom = () =>
        !signal.aborted &&
        useVoiceStore.getState().room === room &&
        useVoiceStore.getState().transition !== "leaving";
      const store = useVoiceStore.getState();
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
          store.setActiveSpeakers(channelId, new Set(speakers.map((speaker) => speaker.identity)));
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
          if (
            participant instanceof LocalParticipant &&
            participant.permissions?.canPublish === false &&
            participant.isMicrophoneEnabled
          ) {
            void participant
              .setMicrophoneEnabled(false)
              .catch((error) =>
                logError("[Voice] Failed to disable restricted microphone:", error),
              );
          }
          syncParticipantState(participant, room);
        })
        .on(RoomEvent.Disconnected, (reason?: DisconnectReason) => {
          if (!isCurrentRoom()) return;
          store.setConnectionState(ConnectionState.Disconnected);
          if (useVoiceStore.getState().transition === "joining") return;
          if (reason === DisconnectReason.PARTICIPANT_REMOVED) {
            console.warn("[Voice] Ejected from the voice channel by a moderator.");
            useUIStore
              .getState()
              .showToast("Ejected from the voice channel by a moderator.", "error");
          } else {
            useUIStore
              .getState()
              .showToast("Voice connection lost. You can rejoin the channel.", "error");
          }
          void leaveVoice();
        });
    },
    [syncParticipantState, leaveVoice],
  );

  const joinVoice = useCallback(
    async (guildId: string, channelId: string, expectedCurrentId: string | null) => {
      const signal = getAccountSignal();
      const current = useVoiceStore.getState();
      // A stale Join or Rejoin button must never disconnect a newer call.
      if (
        current.transition ||
        current.activeChannelId !== expectedCurrentId ||
        current.activeChannelId === channelId
      )
        return;
      const previous =
        current.activeGuildId && current.activeChannelId
          ? { guildId: current.activeGuildId, channelId: current.activeChannelId }
          : current.joinFailure?.channelId === channelId
            ? current.joinFailure.previous
            : null;
      if (current.room) await leaveVoice();
      if (signal.aborted || useVoiceStore.getState().room) return;

      const room = new Room(roomOptions);
      useVoiceStore.setState({
        room,
        activeGuildId: guildId,
        activeChannelId: channelId,
        transition: "joining",
        joinFailure: null,
        connectionState: ConnectionState.Connecting,
        selfState: null,
      });
      const ownsRoom = () => !signal.aborted && useVoiceStore.getState().room === room;
      const joining = () => ownsRoom() && useVoiceStore.getState().transition === "joining";
      let tokenIssued = false;
      let connected = false;
      try {
        const { livekit_url, token } = await joinVoiceChannel(channelId);
        tokenIssued = true;
        if (!joining()) return;
        attachRoomListeners(room, channelId, guildId);
        await room.connect(livekit_url, token, { maxRetries: 1 });
        if (!joining()) return;
        if (room.state !== ConnectionState.Connected)
          throw new Error("Voice connection ended before setup completed");
        syncParticipantState(room.localParticipant, room);
        room.remoteParticipants.forEach((participant) => syncParticipantState(participant, room));
        connected = true;
        useVoiceStore.getState().setTransition(null);
      } catch (error) {
        if (joining()) {
          logError("[Voice] Failed to join channel:", error);
          const failure = normalizeError(error);
          const message = failure.status
            ? failure.message
            : "Unable to connect to voice. Please try again.";
          useVoiceStore.setState({ joinFailure: { channelId, previous, message } });
          if (useChannelStore.getState().activeChannelId !== channelId) {
            useUIStore.getState().showToast(message, "error");
          }
        }
      } finally {
        if (!connected) {
          if (ownsRoom()) useVoiceStore.getState().setTransition("leaving");
          await room.disconnect().catch(() => {});
          if (tokenIssued && !signal.aborted && (ownsRoom() || !useVoiceStore.getState().room)) {
            await leaveVoiceChannel(channelId).catch((error) => {
              logError("[Voice] Failed to release voice credentials:", error);
            });
          }
          if (ownsRoom()) useVoiceStore.getState().endSession();
        }
      }
    },
    [attachRoomListeners, leaveVoice, syncParticipantState],
  );

  // Device permission prompts and SDK operations can take time. Share the
  // pending state across the sidebar, call view, and floating controls.
  const runControl = useCallback(
    async (
      control: VoiceControl,
      action: (room: Room) => Promise<unknown>,
      errorMessage: string,
    ) => {
      const current = useVoiceStore.getState();
      const { room, transition, connectionState, pendingControls } = current;
      if (
        !room ||
        transition ||
        connectionState !== ConnectionState.Connected ||
        pendingControls[control] ||
        pendingControls.device
      )
        return;
      current.setControlPending(control, true);
      try {
        await action(room);
      } catch (error) {
        if (useVoiceStore.getState().room === room) {
          logError("[Voice] Media operation failed:", error);
          useUIStore.getState().showToast(errorMessage, "error");
        }
      } finally {
        if (useVoiceStore.getState().room === room) {
          if (useVoiceStore.getState().transition !== "leaving")
            syncParticipantState(room.localParticipant, room);
          useVoiceStore.getState().setControlPending(control, false);
        }
      }
    },
    [syncParticipantState],
  );

  const toggleMute = useCallback(
    () =>
      runControl(
        "microphone",
        async (room) => {
          if (useVoiceStore.getState().selfState?.server_mute) return;
          await room.localParticipant.setMicrophoneEnabled(
            !room.localParticipant.isMicrophoneEnabled,
          );
        },
        "Could not change microphone. Check your device and browser permissions.",
      ),
    [runControl],
  );

  const toggleDeafen = useCallback(
    () =>
      runControl(
        "deafen",
        async (room) => {
          const { selfState } = useVoiceStore.getState();
          if (selfState?.server_deaf) return;
          const deafened = !selfState?.self_deaf;
          await room.localParticipant.setMetadata(JSON.stringify({ self_deaf: deafened }));
        },
        "Could not change audio playback. Please try again.",
      ),
    [runControl],
  );

  const toggleVideo = useCallback(
    () =>
      runControl(
        "camera",
        async (room) => {
          if (useVoiceStore.getState().selfState?.server_mute) return;
          await room.localParticipant.setCameraEnabled(!room.localParticipant.isCameraEnabled);
        },
        "Could not change camera. Check your device and browser permissions.",
      ),
    [runControl],
  );

  const toggleScreenShare = useCallback(
    () =>
      runControl(
        "screen",
        async (room) => {
          if (useVoiceStore.getState().selfState?.server_mute) return;
          await room.localParticipant.setScreenShareEnabled(
            !room.localParticipant.isScreenShareEnabled,
            { audio: true },
          );
        },
        "Could not change screen sharing. Check your browser permissions.",
      ),
    [runControl],
  );

  return {
    room: store.room,
    connectionState: store.connectionState,
    transition: store.transition,
    pendingControls: store.pendingControls,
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
