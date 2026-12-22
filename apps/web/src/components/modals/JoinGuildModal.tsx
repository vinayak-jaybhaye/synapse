"use client";

import React, { useState } from "react";
import { normalizeError } from "../../lib/api";
import Dialog from "../ui/Dialog";
import Notice from "../ui/Notice";
import { Button } from "../ui/Button";
import { Loader2 } from "lucide-react";

interface JoinGuildModalProps {
  open: boolean;
  onClose: () => void;
  onJoin: (code: string) => Promise<unknown>;
}

export default function JoinGuildModal({ open, onClose, onJoin }: JoinGuildModalProps) {
  const [inviteCode, setInviteCode] = useState("");
  const [error, setError] = useState<string | null>(null);

  const [pending, setPending] = useState(false);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (pending || !inviteCode.trim()) return;
    setPending(true);

    try {
      await onJoin(inviteCode.trim());
      setInviteCode("");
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
    setInviteCode("");
    onClose();
  };

  return (
    <Dialog
      open={open}
      onClose={handleClose}
      title="Join a server"
      description="Enter the invite code shared by a community member."
    >
      <form onSubmit={handleSubmit}>
        <div className="ui-dialog-body space-y-4">
          {error && <Notice tone="error">{error}</Notice>}
          <label className="block space-y-2">
            <span className="ui-label">Invite code</span>
            <input
              type="text"
              required
              autoFocus
              value={inviteCode}
              disabled={pending}
              onChange={(event) => setInviteCode(event.target.value)}
              className="ui-input"
              placeholder="Enter invite code"
            />
          </label>
        </div>
        <div className="ui-dialog-footer">
          <Button variant="ghost" onClick={handleClose} disabled={pending}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={pending || !inviteCode.trim()}>
            {pending && <Loader2 className="size-4 animate-spin" />}Join server
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
