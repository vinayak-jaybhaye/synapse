"use client";

import { createContext, useCallback, useContext, useRef, useState } from "react";
import { getAccountSignal, normalizeError } from "../../lib/api";
import Dialog from "../ui/Dialog";
import { Button } from "../ui/Button";
import Notice from "../ui/Notice";

type Action = () => void | Promise<void>;
interface Editor {
  save: Action;
  discard: Action;
}

export function useSettingsNavigation() {
  const editor = useRef<Editor | null>(null);
  const [destination, setDestination] = useState<Action | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [uploads, setUploads] = useState(0);
  const locked = useRef(false);

  const register = useCallback((actions: Editor) => {
    editor.current = actions;
    return () => {
      editor.current = null;
    };
  }, []);

  const beginUpload = useCallback(() => {
    setUploads((count) => count + 1);
    return () => setUploads((count) => count - 1);
  }, []);

  // Use one lock for toolbar actions, confirmation and the deferred exit.
  // A failed write leaves both the editor and the requested destination intact.
  async function run(action: Action, after?: Action | null) {
    if (locked.current || uploads) return;
    const signal = getAccountSignal();
    locked.current = true;
    setBusy(true);
    setError("");
    try {
      await action();
      if (signal.aborted) return;
      setDestination(null);
      await after?.();
    } catch (err) {
      if (!signal.aborted) setError(normalizeError(err).message);
    } finally {
      locked.current = false;
      setBusy(false);
    }
  }

  function request(next: Action) {
    if (locked.current || uploads || destination) return;
    if (editor.current) {
      setError("");
      setDestination(() => next);
    } else void run(next);
  }

  function keepEditing() {
    if (!locked.current) setDestination(null);
  }

  function resolve(choice: keyof Editor) {
    if (editor.current) void run(editor.current[choice], destination);
    else if (destination) void run(destination);
  }

  return {
    register,
    request,
    resolve,
    busy,
    beginUpload,
    uploading: uploads > 0,
    error,
    confirming: !!destination,
    keepEditing,
  };
}

export const SettingsGuard = createContext<ReturnType<typeof useSettingsNavigation> | null>(null);

export function useSettingsGuard() {
  const guard = useContext(SettingsGuard);
  if (!guard) throw new Error("Settings editor requires SettingsShell");
  return guard;
}

export function UnsavedDialog() {
  const { confirming, keepEditing, resolve, busy, error } = useSettingsGuard();
  if (!confirming) return null;
  return (
    <Dialog
      open
      title="Save your changes?"
      description="Discarding will remove your edits to this section."
      onClose={keepEditing}
      className="z-[91]"
      overlayClassName="z-[90]"
    >
      {error && (
        <div className="ui-dialog-body">
          <Notice tone="error">{error}</Notice>
        </div>
      )}
      <div className="ui-dialog-footer">
        <Button compact variant="ghost" disabled={busy} onClick={keepEditing}>
          Keep editing
        </Button>
        <Button
          compact
          disabled={busy}
          className="text-destructive"
          onClick={() => resolve("discard")}
        >
          Discard
        </Button>
        <Button compact variant="primary" disabled={busy} onClick={() => resolve("save")}>
          {busy ? "Working…" : "Save changes"}
        </Button>
      </div>
    </Dialog>
  );
}
