"use client";

import { ConnectionState } from "livekit-client";
import {
  Headphones,
  HeadphoneOff,
  Loader2,
  Mic,
  MicOff,
  Monitor,
  MonitorOff,
  PhoneOff,
  Video,
  VideoOff,
  Wifi,
  WifiOff,
} from "lucide-react";
import { useVoice } from "../../features/voice/useVoice";
import { useVoiceStore } from "../../features/voice/voiceStore";

export function VoiceStatus() {
  const state = useVoiceStore((s) => s.connectionState);
  const transition = useVoiceStore((s) => s.transition);
  const reconnecting =
    state === ConnectionState.Reconnecting || state === ConnectionState.SignalReconnecting;
  const connected = state === ConnectionState.Connected && !transition;
  const busy = !!transition || reconnecting || state === ConnectionState.Connecting;
  const label =
    transition === "leaving"
      ? "Disconnecting…"
      : reconnecting
        ? "Reconnecting…"
        : connected
          ? "Voice connected"
          : busy
            ? "Connecting…"
            : "Disconnected";
  const Icon = busy ? Loader2 : connected ? Wifi : WifiOff;

  return (
    <span
      role="status"
      className={`inline-flex items-center gap-1.5 text-xs font-medium ${connected ? "text-success" : busy ? "text-warning" : "text-text-muted"}`}
    >
      <Icon className={`size-3.5 shrink-0 ${busy ? "animate-spin" : ""}`} />
      {label}
    </span>
  );
}

export default function VoiceControls({ compact = false }: { compact?: boolean }) {
  const {
    connectionState,
    transition,
    pendingControls,
    selfState,
    toggleMute,
    toggleDeafen,
    toggleVideo,
    toggleScreenShare,
    leaveVoice,
  } = useVoice();
  const ready = connectionState === ConnectionState.Connected && !transition && !!selfState;
  const muted = selfState?.self_mute || selfState?.server_mute;
  const deafened = selfState?.self_deaf || selfState?.server_deaf;
  const controls = [
    {
      key: "microphone",
      shortLabel: muted ? "Unmute" : "Mute",
      label: selfState?.server_mute
        ? "Microphone restricted by server"
        : muted
          ? "Unmute microphone"
          : "Mute microphone",
      Icon: muted ? MicOff : Mic,
      selected: !!muted,
      destructive: !!muted,
      restricted: selfState?.server_mute,
      action: toggleMute,
    },
    {
      key: "deafen",
      shortLabel: deafened ? "Undeafen" : "Deafen",
      label: selfState?.server_deaf
        ? "Audio restricted by server"
        : deafened
          ? "Undeafen audio"
          : "Deafen audio",
      Icon: deafened ? HeadphoneOff : Headphones,
      selected: !!deafened,
      destructive: !!deafened,
      restricted: selfState?.server_deaf,
      action: toggleDeafen,
    },
    {
      key: "camera",
      shortLabel: "Camera",
      label: selfState?.video ? "Turn off camera" : "Turn on camera",
      Icon: selfState?.video ? Video : VideoOff,
      selected: !!selfState?.video,
      restricted: selfState?.server_mute,
      action: toggleVideo,
    },
    {
      key: "screen",
      shortLabel: "Share",
      label: selfState?.screen_share ? "Stop screen sharing" : "Share screen",
      Icon: selfState?.screen_share ? Monitor : MonitorOff,
      selected: !!selfState?.screen_share,
      restricted: selfState?.server_mute,
      action: toggleScreenShare,
    },
  ] as const;

  return (
    <div className={`flex flex-wrap items-center justify-center ${compact ? "gap-1" : "gap-2"}`}>
      {controls.map(({ key, label, shortLabel, Icon, selected, restricted, action, ...style }) => {
        const pending = pendingControls[key];
        return (
          <button
            key={key}
            type="button"
            onClick={action}
            disabled={!ready || restricted || pending || !!pendingControls.device}
            aria-label={label}
            title={label}
            aria-pressed={selected}
            aria-busy={!!pending}
            className={`flex flex-col items-center justify-center rounded-xl border transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${compact ? "size-9" : "h-[58px] min-w-[54px] gap-1 px-2"} ${"destructive" in style && style.destructive ? "bg-destructive/10 text-destructive border-destructive/25 hover:bg-destructive/20" : selected ? "bg-surface-selected text-accent-text border-accent-border hover:bg-surface-hover" : "bg-bg-elevated border-border-custom text-text-secondary hover:bg-surface-hover hover:text-text-primary"}`}
          >
            {pending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Icon className={compact ? "size-4" : "size-5"} />
            )}
            {!compact && <span className="text-xxs font-medium">{shortLabel}</span>}
          </button>
        );
      })}
      <button
        type="button"
        onClick={leaveVoice}
        disabled={transition === "leaving"}
        aria-label={transition === "joining" ? "Cancel joining" : "Disconnect voice"}
        title={transition === "joining" ? "Cancel joining" : "Disconnect voice"}
        className={`flex flex-col items-center justify-center rounded-xl bg-destructive-solid text-white hover:brightness-110 transition-colors disabled:opacity-50 ${compact ? "size-9" : "h-[58px] min-w-[60px] gap-1 px-3"}`}
      >
        {transition === "leaving" ? (
          <Loader2 className="size-4 animate-spin" />
        ) : (
          <PhoneOff className={compact ? "size-4" : "size-5"} />
        )}
        {!compact && (
          <span className="text-xxs font-medium">
            {transition === "joining" ? "Cancel" : "Leave"}
          </span>
        )}
      </button>
    </div>
  );
}
