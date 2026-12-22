"use client";

import React, { useState } from "react";
import { normalizeError } from "../../lib/api";
import Dialog from "../ui/Dialog";
import Notice from "../ui/Notice";
import { Button } from "../ui/Button";
import { Loader2 } from "lucide-react";

interface CreateGuildModalProps {
  open: boolean;
  onClose: () => void;
  onCreate: (params: { name: string; description?: string }) => Promise<unknown>;
}

export default function CreateGuildModal({ open, onClose, onCreate }: CreateGuildModalProps) {
  const [guildName, setGuildName] = useState("");
  const [error, setError] = useState<string | null>(null);

  const [pending, setPending] = useState(false);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (pending || !guildName.trim()) return;
    setPending(true);

    try {
      await onCreate({ name: guildName.trim() });
      setGuildName("");
      onClose();
    } catch (err: unknown) {
      setError(normalizeError(err).message);
    } finally {
      setPending(false);
    }
  };

  const handleClose = () => {
    if (pending) return;
    setError(null);
    setGuildName("");
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={handleClose}
      title="Create a server"
      description="Bring your community together in one place."
    >
      <form onSubmit={handleSubmit}>
        <div className="ui-dialog-body space-y-4">
          {error && <Notice tone="error">{error}</Notice>}
          <label className="block space-y-2">
            <span className="ui-label">Server name</span>
            <input
              type="text"
              required
              autoFocus
              value={guildName}
              disabled={pending}
              onChange={(event) => setGuildName(event.target.value)}
              className="ui-input"
              placeholder="e.g. Studio Collective"
            />
          </label>
        </div>
        <div className="ui-dialog-footer">
          <Button variant="ghost" onClick={handleClose} disabled={pending}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={pending || !guildName.trim()}>
            {pending && <Loader2 className="size-4 animate-spin" />}Create server
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
