import { useEffect, useRef, useState } from "react";
import { getAccountSignal } from "../../lib/api";
import { logError } from "../../lib/logging";
import { getMediaUrl } from "../../lib/media";
import { mediaApi } from "../../services/api/media";

// A completed upload belongs to the editor until the settings write succeeds.
// Replacement, discard and unmount release only uploads still owned here.
export function useStagedImage(key?: string | null) {
  const [staged, setStaged] = useState<{ id: string; url: string } | null>(null);
  const [removed, setRemoved] = useState(false);
  const saved = useRef<string | null>(null);

  useEffect(() => {
    if (!staged) return;
    const signal = getAccountSignal();
    return () => {
      URL.revokeObjectURL(staged.url);
      if (!signal.aborted && saved.current !== staged.id) {
        mediaApi.cancelUpload(staged.id).catch((err) => logError("Failed to cancel upload", err));
      }
    };
  }, [staged]);

  function reset() {
    setStaged(null);
    setRemoved(false);
  }

  return {
    dirty: !!staged || removed,
    uploadId: staged?.id,
    removed,
    reset,
    commit() {
      saved.current = staged?.id ?? null;
      reset();
    },
    control: {
      currentUrl: removed ? null : (staged?.url ?? (key ? getMediaUrl(key) : null)),
      onUploadSuccess(id: string, url: string) {
        setStaged({ id, url });
        setRemoved(false);
      },
      onRemove() {
        setStaged(null);
        setRemoved(!!key);
      },
    },
  };
}
