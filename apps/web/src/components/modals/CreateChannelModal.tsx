"use client";

import React, { useState } from "react";
import { useChannelStore } from "../../store/channel-store";
import { normalizeError } from "../../lib/api";
import Dialog from "../ui/Dialog";
import Notice from "../ui/Notice";
import { Button } from "../ui/Button";
import { Loader2, Hash, Volume2 } from "lucide-react";

interface CreateChannelModalProps {
  open: boolean;
  onClose: () => void;
  onCreate: (params: { name: string; type: number; topic?: string }) => Promise<unknown>;
}

export default function CreateChannelModal({ open, onClose, onCreate }: CreateChannelModalProps) {
  const { selectChannel } = useChannelStore();
  const [channelName, setChannelName] = useState("");
  const [channelType, setChannelType] = useState(0);
  const [error, setError] = useState<string | null>(null);

  const [pending, setPending] = useState(false);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (pending || !channelName.trim()) return;
    setPending(true);

    try {
      const newChan = (await onCreate({
        name: channelName.trim(),
        type: channelType,
      })) as { id: string };
      setChannelName("");
      onClose();

      // Auto select the new text channel
      if (channelType === 0 && newChan?.id) {
        selectChannel(newChan.id);
      }
    } catch (err: unknown) {
      setError(normalizeError(err).message);
    } finally {
      setPending(false);
    }
  };

  const handleClose = () => {
    if (pending) return;
    setError(null);
    setChannelName("");
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={handleClose}
      title="Create a channel"
      description="Choose how people will use this channel."
    >
      <form onSubmit={handleSubmit}>
        <div className="ui-dialog-body space-y-4">
          {error && <Notice tone="error">{error}</Notice>}
          <fieldset className="space-y-2">
            <legend className="ui-label mb-2">Channel type</legend>
            <div className="grid grid-cols-2 gap-2">
              {[
                { value: 0, label: "Text", hint: "Messages and files", Icon: Hash },
                { value: 1, label: "Voice", hint: "Audio and video", Icon: Volume2 },
              ].map(({ value, label, hint, Icon }) => (
                <label
                  key={value}
                  className={`focus-card flex cursor-pointer flex-col gap-2 rounded-xl border p-3 ${channelType === value ? "border-accent-border bg-surface-selected" : "border-border-custom hover:bg-surface-hover"}`}
                >
                  <input
                    type="radio"
                    className="sr-only"
                    name="channel_type"
                    checked={channelType === value}
                    onChange={() => setChannelType(value)}
                    disabled={pending}
                  />
                  <Icon className="size-5 text-accent-text" />
                  <span className="text-sm font-semibold">{label}</span>
                  <span className="text-xs text-text-muted">{hint}</span>
                </label>
              ))}
            </div>
          </fieldset>
          <label className="block space-y-2">
            <span className="ui-label">Channel name</span>
            <input
              type="text"
              required
              autoFocus
              value={channelName}
              disabled={pending}
              onChange={(event) => setChannelName(event.target.value)}
              className="ui-input"
              placeholder="e.g. general"
            />
          </label>
        </div>
        <div className="ui-dialog-footer">
          <Button variant="ghost" onClick={handleClose} disabled={pending}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={pending || !channelName.trim()}>
            {pending && <Loader2 className="size-4 animate-spin" />}Create channel
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
