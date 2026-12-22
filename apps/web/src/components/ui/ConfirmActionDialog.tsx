"use client";

import { useState } from "react";
import { Loader2 } from "lucide-react";
import { normalizeError } from "../../lib/api";
import Dialog from "./Dialog";
import Notice from "./Notice";
import { Button } from "./Button";

export interface ConfirmAction {
  title: string;
  description: string;
  confirmLabel: string;
  variant?: "danger" | "primary";
  withReason?: boolean;
  run: (reason: string) => Promise<void>;
}

export default function ConfirmActionDialog({
  action,
  onClose,
}: {
  action: ConfirmAction;
  onClose: () => void;
}) {
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (pending) return;
    setPending(true);
    setError("");
    try {
      await action.run(reason.trim());
      onClose();
    } catch (error) {
      setError(normalizeError(error).message);
    } finally {
      setPending(false);
    }
  };
  return (
    <Dialog
      open
      onClose={() => {
        if (!pending) onClose();
      }}
      title={action.title}
      description={action.description}
      className="z-[91]"
      overlayClassName="z-[90]"
    >
      <form onSubmit={submit}>
        {(action.withReason || error) && (
          <div className="ui-dialog-body space-y-3">
            {error && <Notice tone="error">{error}</Notice>}
            {action.withReason && (
              <label className="block space-y-2">
                <span className="ui-label">Reason (optional)</span>
                <textarea
                  className="ui-input min-h-24 resize-y"
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                  disabled={pending}
                  placeholder="Add a reason"
                />
              </label>
            )}
          </div>
        )}
        <div className="ui-dialog-footer">
          <Button onClick={onClose} disabled={pending}>
            Cancel
          </Button>
          <Button type="submit" variant={action.variant || "danger"} disabled={pending}>
            {pending && <Loader2 className="size-4 animate-spin" />}
            {action.confirmLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
