import { useCallback, useRef } from "react";
import { getAccountSignal, normalizeError } from "../../lib/api";
import { useDMs } from "../../services/query/useDMs";
import { useSendMessage } from "../../services/query/useMessages";
import { useChannelStore } from "../../store/channel-store";
import { releasePreviews, Submission, useOutbox } from "../../store/outbox-store";

export function useMessageDelivery(channelId: string, onSent: () => void) {
  const { createDM, dms } = useDMs();
  const { mutateAsync: send } = useSendMessage();
  const creating = useRef<Promise<string> | null>(null);

  // A first DM may have multiple uploads. Resolve the real channel once for
  // the whole composer, even if the first message itself is rejected.
  const resolveChannel = useCallback(async () => {
    if (!channelId.startsWith("pending-dm-")) return channelId;
    const signal = getAccountSignal();
    const recipientId = channelId.slice("pending-dm-".length);
    const existing = dms.find((dm) => dm.recipient.id === recipientId);
    creating.current ??= existing
      ? Promise.resolve(existing.channel_id)
      : createDM(recipientId)
          .then((dm) => dm.channel_id)
          .catch((error) => {
            creating.current = null;
            throw error;
          });
    const id = await creating.current;
    signal.throwIfAborted();
    const channels = useChannelStore.getState();
    if (channels.activeChannelId === channelId) channels.selectChannel(id);
    return id;
  }, [channelId, createDM, dms]);

  const deliver = async (item: Submission) => {
    const signal = getAccountSignal();
    const outbox = useOutbox.getState();
    if (!outbox.start(item)) return;

    let destination: string | undefined;
    try {
      destination = await resolveChannel();
      signal.throwIfAborted();
      await send({
        channelId: destination,
        content: item.content,
        attachmentUploadIds: item.uploads.map((upload) => upload.uploadId!),
        replyToMessageId: item.reply?.id,
        mentions: Array.from(item.content.matchAll(/<@(\d+)>/g), (match) => match[1]),
      });
    } catch (error) {
      if (signal.aborted) return;
      const { status, message } = normalizeError(error);
      const uncertain = !!destination && (!status || status >= 500 || status === 408);
      outbox.fail(item.id, {
        uncertain,
        reason: uncertain
          ? "Check the conversation before resending. The message may have arrived."
          : message,
      });
      return;
    }
    if (signal.aborted) return;
    outbox.remove(item.id);
    releasePreviews(item);
    if (useChannelStore.getState().activeChannelId === destination) onSent();
  };

  return { deliver, resolveChannel };
}
