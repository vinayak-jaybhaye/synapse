import { useLayoutEffect } from "react";
import Notice from "../ui/Notice";
import { useSettingsGuard } from "./SettingsGuard";
import { Loader2 } from "lucide-react";
import { Button } from "../ui/Button";

interface UnsavedChangesBarProps {
  show: boolean;
  onSave: () => Promise<void>;
  onDiscard: () => void;
}

export default function UnsavedChangesBar({ show, onSave, onDiscard }: UnsavedChangesBarProps) {
  const { register, resolve, busy, uploading, error, confirming } = useSettingsGuard();
  useLayoutEffect(() => {
    if (show) return register({ save: onSave, discard: onDiscard });
  }, [register, show, onSave, onDiscard]);
  if (!show) return error && !confirming ? <Notice tone="error">{error}</Notice> : null;
  return (
    <div className="sticky bottom-0 z-20 mt-auto w-full pt-4">
      {error && !confirming && <Notice tone="error">{error}</Notice>}
      <div
        className="ui-card flex flex-wrap items-center justify-between gap-3 p-3 shadow-lg"
        role="status"
      >
        <span className="flex items-center gap-2 text-sm font-medium">
          <span className="size-2 rounded-full bg-warning" /> Unsaved changes
        </span>
        <div className="ml-auto flex items-center gap-2">
          <Button
            variant="ghost"
            compact
            onClick={() => resolve("discard")}
            disabled={busy || uploading}
          >
            Reset
          </Button>
          <Button
            variant="primary"
            compact
            onClick={() => resolve("save")}
            disabled={busy || uploading}
          >
            {busy && <Loader2 className="size-4 animate-spin" />}Save changes
          </Button>
        </div>
      </div>
    </div>
  );
}
