import { useOutbox, releasePreviews, OutboxItem } from "../../store/outbox-store";
import { mediaApi } from "../../services/api/media";
import { logError } from "../../lib/logging";
import { Button } from "../ui/Button";

interface Props {
  destination: string;
  canSend: boolean;
  canEdit: boolean;
  onRetry: (item: OutboxItem) => void;
  onEdit: (item: OutboxItem) => void;
}

function discard(item: OutboxItem) {
  useOutbox.getState().remove(item.id);
  releasePreviews(item);
  for (const upload of item.uploads) {
    if (upload.uploadId && !item.failure?.uncertain) {
      mediaApi
        .cancelUpload(upload.uploadId)
        .catch((error) => logError("Failed to discard upload", error));
    }
  }
}

export default function DeliveryStatus({ destination, canSend, canEdit, onRetry, onEdit }: Props) {
  const items = useOutbox((state) => state.items).filter(
    (item) => item.destination === destination,
  );
  if (!items.length) return null;
  return (
    <div className="max-h-[30dvh] overflow-y-auto divide-y divide-border-custom border-b border-border-custom">
      {items.map((item) => (
        <div key={item.id} className="px-3 py-2 text-xs">
          {!item.failure ? (
            <span role="status" className="text-text-muted">
              Sending…
            </span>
          ) : (
            <>
              <div role="alert">
                <strong className="text-destructive">
                  {item.failure.uncertain ? "Delivery unconfirmed" : "Message didn’t send"}
                </strong>
                <p className="mt-1 break-words text-text-secondary">{item.failure.reason}</p>
              </div>
              <p className="my-1 line-clamp-2 break-all text-sm">
                {item.reply && (
                  <span className="text-text-muted">Reply to @{item.reply.author.username} · </span>
                )}
                {[item.text, ...item.uploads.map((upload) => upload.file.name)]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
              <div className="flex flex-wrap gap-1">
                <Button compact disabled={!canSend} onClick={() => onRetry(item)}>
                  {item.failure.uncertain ? "Resend" : "Retry"}
                </Button>
                <Button
                  compact
                  variant="ghost"
                  disabled={!canEdit || !canSend}
                  onClick={() => onEdit(item)}
                >
                  Edit
                </Button>
                <Button compact variant="ghost" onClick={() => discard(item)}>
                  Discard
                </Button>
              </div>
              {!canEdit && (
                <p className="mt-1 text-text-muted">
                  Send or clear your current draft to edit this message.
                </p>
              )}
            </>
          )}
        </div>
      ))}
    </div>
  );
}
