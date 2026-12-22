import { Fragment, type ComponentProps } from "react";
import { Message } from "../../types";
import { messageGrouping } from "./messageGrouping";
import MessageItem from "./MessageItem";

type Props = Omit<ComponentProps<typeof MessageItem>, "msg" | "onReply" | "grouped"> & {
  messages: Message[];
  onReply: (message: Message) => void;
};

function dateLabel(value: string) {
  const date = new Date(value);
  const today = new Date();
  if (date.toDateString() === today.toDateString()) return "Today";
  today.setDate(today.getDate() - 1);
  if (date.toDateString() === today.toDateString()) return "Yesterday";
  return date.toLocaleDateString(undefined, {
    month: "long",
    day: "numeric",
    ...(date.getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
  });
}

export default function MessageTimeline({ messages, onReply, ...actions }: Props) {
  return (
    <div className="flex min-w-0 flex-col">
      {messages.map((message, index) => {
        const grouping = messageGrouping(messages[index - 1], message);
        return (
          <Fragment key={message.id}>
            {grouping === "day" && (
              <div className="mb-3 mt-5 first:mt-3 flex items-center gap-3 text-xs font-medium text-text-muted">
                <span className="h-px flex-1 bg-border-custom" aria-hidden="true" />
                <time dateTime={message.created_at}>{dateLabel(message.created_at)}</time>
                <span className="h-px flex-1 bg-border-custom" aria-hidden="true" />
              </div>
            )}
            <MessageItem
              msg={message}
              grouped={grouping === "continuation"}
              onReply={() => onReply(message)}
              {...actions}
            />
          </Fragment>
        );
      })}
    </div>
  );
}
