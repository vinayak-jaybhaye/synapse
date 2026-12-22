"use client";

import React, { useState } from "react";
import Dialog from "../ui/Dialog";
import Notice from "../ui/Notice";
import { Button } from "../ui/Button";
import { Copy, Check, RefreshCw } from "lucide-react";
import { useUIStore } from "../../store/ui-store";
import { useGuildStore } from "../../store/guild-store";
import { useCreateInvite } from "../../services/query/useInvites";
import { useGuilds } from "../../services/query/useGuilds";
import { normalizeError } from "../../lib/api";
import { copyToClipboard } from "../../lib/utils";

export default function InviteModal() {
  const { showInviteModal, setShowInviteModal } = useUIStore();
  const { activeGuildId } = useGuildStore();
  const { guilds } = useGuilds();
  const { createInvite, isCreating } = useCreateInvite();

  const [inviteCode, setInviteCode] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const activeGuild = guilds.find((g) => g.id === activeGuildId);

  const handleGenerateInvite = React.useCallback(async () => {
    if (!activeGuildId) return;
    try {
      setError(null);
      const res = await createInvite({ guildId: activeGuildId });
      setInviteCode(res.code);
    } catch (err: unknown) {
      setError(normalizeError(err).message);
    }
  }, [activeGuildId, createInvite]);

  // Generate invite code when modal opens
  React.useEffect(() => {
    if (showInviteModal && activeGuildId && !inviteCode && !error && !isCreating) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      handleGenerateInvite();
    }
    if (!showInviteModal) {
      // reset state on close
      setInviteCode(null);
      setCopied(false);
      setError(null);
    }
  }, [showInviteModal, activeGuildId, inviteCode, handleGenerateInvite, error, isCreating]);

  const handleCopy = async () => {
    if (!inviteCode) return;
    const ok = await copyToClipboard(inviteCode);
    if (ok) {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    }
  };

  return (
    <Dialog
      open={showInviteModal}
      onClose={() => setShowInviteModal(false)}
      title={`Invite to ${activeGuild?.name || "server"}`}
      description="Share an invite code with people you want to join."
    >
      <div className="ui-dialog-body space-y-4">
        {error && <Notice tone="error">{error}</Notice>}
        <label className="block space-y-2">
          <span className="ui-label">Invite code</span>
          <div className="flex gap-2">
            <input
              className="ui-input font-mono min-w-0"
              readOnly
              value={inviteCode || ""}
              placeholder={isCreating ? "Generating…" : "Invite code unavailable"}
              onFocus={(event) => event.currentTarget.select()}
            />
            <Button variant="primary" onClick={handleCopy} disabled={!inviteCode || isCreating}>
              {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
              {copied ? "Copied" : "Copy"}
            </Button>
          </div>
        </label>
        <div className="flex items-center justify-between gap-3">
          <p className="text-xs text-text-muted">Expires in 7 days.</p>
          {error && (
            <Button compact onClick={handleGenerateInvite} disabled={isCreating}>
              <RefreshCw className="size-4" /> Try again
            </Button>
          )}
        </div>
      </div>
    </Dialog>
  );
}
