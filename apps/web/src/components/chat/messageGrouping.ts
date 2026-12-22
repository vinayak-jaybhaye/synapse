import type { Message } from "../../types";

type TimelineEntry = Pick<
  Message,
  "created_at" | "author_id" | "reply_preview" | "reply_to_message_id" | "deleted"
>;

export function messageGrouping(previous: TimelineEntry | undefined, message: TimelineEntry) {
  const date = new Date(message.created_at);
  const priorDate = previous && new Date(previous.created_at);
  if (!priorDate || date.toDateString() !== priorDate.toDateString()) return "day";
  const elapsed = date.getTime() - priorDate.getTime();
  if (
    previous.author_id !== message.author_id ||
    message.reply_preview ||
    message.reply_to_message_id ||
    previous.deleted ||
    message.deleted ||
    elapsed < 0 ||
    elapsed >= 5 * 60 * 1000
  )
    return "author";
  return "continuation";
}
