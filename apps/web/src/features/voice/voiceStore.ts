import { create } from "zustand";
import { Room, ConnectionState } from "livekit-client";
import { VoiceParticipant, VoiceState, VoiceStateEvent } from "./types";

export type { VoiceParticipant, VoiceState, VoiceStateEvent };

export type VoiceTransition = "joining" | "leaving" | null;
export type VoiceControl = "microphone" | "deafen" | "camera" | "screen" | "device";

interface VoiceStore {
  // ── Connection ──────────────────────────────────────────────────────────────
  activeGuildId: string | null;
  activeChannelId: string | null;
  room: Room | null;
  connectionState: ConnectionState;
  transition: VoiceTransition;
  joinFailure: {
    channelId: string;
    previous: { guildId: string; channelId: string } | null;
    message: string;
  } | null;
  pendingControls: Partial<Record<VoiceControl, boolean>>;
  setTransition(transition: VoiceTransition): void;
  setControlPending(control: VoiceControl, pending: boolean): void;
  endSession(): void;

  // ── Participants (keyed by user_id string) ──────────────────────────────────
  participants: Map<string, VoiceParticipant>;

  // ── Own state (mirrors what backend has) ────────────────────────────────────
  selfState: VoiceState | null;

  // ── Actions ─────────────────────────────────────────────────────────────────
  clearActive(): void;
  setConnectionState(state: ConnectionState): void;
  setSelfState(state: Partial<VoiceState> | null): void;

  /** Update or insert a participant (from LiveKit participant events) */
  setParticipant(userId: string, partial: Partial<VoiceParticipant>): void;

  /** Remove a participant when they leave LiveKit */
  removeParticipant(userId: string): void;

  /**
   * Process a VOICE_STATE_UPDATE event from the gateway.
   * Updates server-enforced fields for any participant; never touches `speaking`.
   */
  updateFromGatewayEvent(event: VoiceStateEvent): void;

  /**
   * Update the speaking flag for a participant.
   * ONLY called from LiveKit's ActiveSpeakersChanged event — never from the gateway.
   */
  setActiveSpeakers(channelId: string, speakerIds: Set<string>): void;
}

export const useVoiceStore = create<VoiceStore>((set, get) => ({
  activeGuildId: null,
  activeChannelId: null,
  room: null,
  connectionState: ConnectionState.Disconnected,
  transition: null,
  joinFailure: null,
  pendingControls: {},
  participants: new Map(),
  selfState: null,

  setTransition(transition) {
    set({ transition });
  },

  setControlPending(control, pending) {
    set((s) => ({ pendingControls: { ...s.pendingControls, [control]: pending } }));
  },

  endSession() {
    const { participants, activeChannelId, room } = get();
    const remaining = new Map(participants);
    for (const [id, participant] of remaining) {
      if (participant.channel_id !== activeChannelId) continue;
      if (id === room?.localParticipant.identity) {
        remaining.delete(id);
      } else {
        remaining.set(id, {
          ...participant,
          speaking: false,
          audioTrack: undefined,
          videoTrack: undefined,
          screenShareTrack: undefined,
          screenShareAudioTrack: undefined,
        });
      }
    }
    set({
      activeGuildId: null,
      activeChannelId: null,
      room: null,
      connectionState: ConnectionState.Disconnected,
      transition: null,
      pendingControls: {},
      selfState: null,
      participants: remaining,
    });
  },

  clearActive() {
    set({
      activeGuildId: null,
      activeChannelId: null,
      room: null,
      connectionState: ConnectionState.Disconnected,
      transition: null,
      pendingControls: {},
      joinFailure: null,
      participants: new Map(),
      selfState: null,
    });
  },

  setConnectionState(state) {
    set({ connectionState: state });
  },

  setSelfState(state) {
    if (!state) {
      set({ selfState: null });
    } else {
      set((s) => ({
        selfState: s.selfState ? { ...s.selfState, ...state } : (state as VoiceState),
      }));
    }
  },

  setParticipant(userId, partial) {
    set((s) => {
      const updated = new Map(s.participants);
      const existing =
        updated.get(userId) ??
        ({
          user_id: userId,
          channel_id: s.activeChannelId ?? "",
          guild_id: s.activeGuildId ?? "",
          self_mute: false,
          self_deaf: false,
          server_mute: false,
          server_deaf: false,
          video: false,
          screen_share: false,
          joined_at: new Date().toISOString(),
          username: userId,
          speaking: false,
        } as VoiceParticipant);
      const moved = partial.channel_id !== undefined && partial.channel_id !== existing.channel_id;
      updated.set(userId, {
        ...existing,
        ...(moved
          ? {
              speaking: false,
              audioTrack: undefined,
              videoTrack: undefined,
              screenShareTrack: undefined,
              screenShareAudioTrack: undefined,
            }
          : {}),
        ...partial,
      });
      return { participants: updated };
    });
  },

  removeParticipant(userId) {
    set((s) => {
      const updated = new Map(s.participants);
      updated.delete(userId);
      return { participants: updated };
    });
  },

  updateFromGatewayEvent(event) {
    const { state, action } = event;
    const { activeGuildId, activeChannelId } = get();
    const isActiveRoom = state.guild_id === activeGuildId && state.channel_id === activeChannelId;
    const userId = state.user_id;

    if (action === "leave") {
      const participant = get().participants.get(userId);
      if (participant?.channel_id === state.channel_id && participant.guild_id === state.guild_id) {
        get().removeParticipant(userId);
      }
      // If it's us, clear our own state
      if (isActiveRoom && get().selfState?.user_id === userId) {
        set({ selfState: null });
      }
      return;
    }

    // LiveKit has the current media flags for participants in our connected room.
    // Gateway updates still carry server-enforced restrictions and presence.
    const { participants, room, selfState } = get();
    const existing = participants.get(userId);
    const liveParticipant =
      isActiveRoom &&
      existing?.channel_id === state.channel_id &&
      (room?.localParticipant.identity === userId || room?.remoteParticipants.has(userId));
    const mediaState =
      liveParticipant && existing
        ? {
            self_mute: existing.self_mute,
            self_deaf: existing.self_deaf,
            video: existing.video,
            screen_share: existing.screen_share,
          }
        : {};
    get().setParticipant(userId, {
      ...state,
      ...mediaState,
      speaking: existing?.channel_id === state.channel_id ? existing.speaking : false,
    });
    if (isActiveRoom && selfState?.user_id === userId) {
      set({ selfState: { ...state, ...mediaState } });
    }
  },

  setActiveSpeakers(channelId, speakerIds) {
    set((s) => {
      let updated: Map<string, VoiceParticipant> | undefined;
      for (const [id, participant] of s.participants) {
        if (participant.channel_id !== channelId) continue;
        const speaking = speakerIds.has(id);
        if (participant.speaking === speaking) continue;
        updated ??= new Map(s.participants);
        updated.set(id, { ...participant, speaking });
      }
      return updated ? { participants: updated } : s;
    });
  },
}));
