"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { ConnectionState, RoomEvent } from "livekit-client";
import { Mic, Settings, Video, Volume2, X } from "lucide-react";
import { useEffect, useState } from "react";
import { useVoiceStore } from "../../features/voice/voiceStore";
import { logError } from "../../lib/logging";

const deviceKinds = [
  { kind: "audioinput", label: "Microphone", Icon: Mic },
  { kind: "videoinput", label: "Camera", Icon: Video },
  { kind: "audiooutput", label: "Speaker", Icon: Volume2 },
] as const;

export default function VoiceDeviceSettings() {
  const [open, setOpen] = useState(false);
  const room = useVoiceStore((s) => s.room);
  const connected = useVoiceStore(
    (s) => s.connectionState === ConnectionState.Connected && !s.transition,
  );
  const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);
  const [selected, setSelected] = useState<Partial<Record<MediaDeviceKind, string>>>({});
  const pending = useVoiceStore((s) => !!s.pendingControls.device);
  const mediaPending = useVoiceStore(
    (s) => !!(s.pendingControls.microphone || s.pendingControls.camera),
  );
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    let active = true;
    const media = navigator.mediaDevices;
    const refresh = async () => {
      try {
        if (!media?.enumerateDevices) throw new Error("Device access unavailable");
        const available = await media.enumerateDevices();
        if (!active) return;
        setDevices(available.filter((device) => device.deviceId && device.deviceId !== "default"));
        setSelected(
          Object.fromEntries(
            deviceKinds.map(({ kind }) => [kind, room?.getActiveDevice(kind) || "default"]),
          ),
        );
      } catch {
        if (active) setError("Unable to access media devices. Check browser permissions.");
      }
    };
    void refresh();
    media?.addEventListener("devicechange", refresh);
    room?.on(RoomEvent.ActiveDeviceChanged, refresh);
    return () => {
      active = false;
      media?.removeEventListener("devicechange", refresh);
      room?.off(RoomEvent.ActiveDeviceChanged, refresh);
    };
  }, [open, room]);

  const switchDevice = async (kind: MediaDeviceKind, deviceId: string) => {
    const current = useVoiceStore.getState();
    if (
      !room ||
      current.room !== room ||
      !connected ||
      current.pendingControls.device ||
      current.pendingControls.microphone ||
      current.pendingControls.camera
    )
      return;
    current.setControlPending("device", true);
    setError("");
    try {
      const changed = await room.switchActiveDevice(kind, deviceId, deviceId !== "default");
      if (!changed) throw new Error("Device could not be switched");
      if (useVoiceStore.getState().room === room) {
        setSelected((previous) => ({
          ...previous,
          [kind]: room.getActiveDevice(kind) || deviceId,
        }));
      }
    } catch (err) {
      logError("[Voice] Failed to switch device:", err);
      setError("Could not switch device. Check that it is connected and available.");
    } finally {
      if (useVoiceStore.getState().room === room) current.setControlPending("device", false);
    }
  };

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) setError("");
      }}
    >
      <Dialog.Trigger asChild>
        <button
          type="button"
          aria-label="Call device settings"
          title="Call device settings"
          className="ui-icon-button"
        >
          <Settings className="size-4" />
        </button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="ui-dialog-overlay" />
        <Dialog.Content className="ui-dialog max-w-sm p-5">
          <div className="flex items-center justify-between gap-3">
            <Dialog.Title className="text-lg font-semibold">Voice & video devices</Dialog.Title>
            <Dialog.Close aria-label="Close device settings" className="ui-icon-button">
              <X className="size-5" />
            </Dialog.Close>
          </div>
          <Dialog.Description className="mt-1 text-sm text-text-secondary">
            Choose the devices used in your active call.
          </Dialog.Description>
          {!connected && (
            <p className="mt-3 text-sm text-warning">Connect to voice to change active devices.</p>
          )}
          <div className="my-5 space-y-4">
            {deviceKinds.map(({ kind, label, Icon }) => (
              <label key={kind} className="block space-y-2 text-sm font-medium">
                <span className="flex items-center gap-2">
                  <Icon className="size-4 text-accent-text" />
                  {label}
                </span>
                <select
                  value={selected[kind] || "default"}
                  onChange={(event) => void switchDevice(kind, event.target.value)}
                  disabled={!connected || pending || mediaPending}
                  className="ui-input"
                >
                  <option value="default">System default</option>
                  {devices
                    .filter((device) => device.kind === kind)
                    .map((device, index) => (
                      <option key={device.deviceId} value={device.deviceId}>
                        {device.label || `${label} ${index + 1}`}
                      </option>
                    ))}
                </select>
              </label>
            ))}
          </div>
          {pending && (
            <p role="status" className="text-sm text-accent-text">
              Switching device…
            </p>
          )}
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
