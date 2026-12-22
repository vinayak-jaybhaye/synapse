import { Hash, Volume2 } from "lucide-react";
import type { UserSummary } from "../../types";
import Avatar from "../ui/Avatar";

type Conversation =
  { kind: "dm"; recipient: UserSummary } | { kind: "text" | "voice"; name: string };

interface Props {
  conversation: Conversation;
  empty: boolean;
  canSend: boolean;
}

export default function ConversationStart({ conversation, empty, canSend }: Props) {
  const direct = conversation.kind === "dm";
  const voice = conversation.kind === "voice";
  const name = direct
    ? conversation.recipient.display_name || conversation.recipient.username
    : conversation.name;
  const label = direct ? `your conversation with ${name}` : voice ? `${name} chat` : `#${name}`;

  if (!empty) {
    return (
      <p className="truncate pt-4 text-xs text-text-muted" title={`Beginning of ${label}`}>
        Beginning of {label}
      </p>
    );
  }

  const Icon = voice ? Volume2 : Hash;
  return (
    <div className="flex flex-col items-start gap-2 pt-6 pb-4">
      {direct ? (
        <Avatar
          id={conversation.recipient.id}
          name={name}
          mediaKey={conversation.recipient.avatar_key}
          className="size-14"
        />
      ) : (
        <span className="flex size-12 items-center justify-center rounded-xl bg-surface-selected text-accent-text">
          <Icon className="size-6" />
        </span>
      )}
      <h2 className="max-w-full text-xl font-semibold tracking-tight [overflow-wrap:anywhere]">
        {direct ? name : voice ? `Chat in ${name}` : `Welcome to #${name}`}
      </h2>
      <p className="text-sm text-text-secondary">
        {!canSend
          ? "No messages yet."
          : direct
            ? "Send a message to start your conversation."
            : voice
              ? "You can chat here without joining voice."
              : "Start the conversation with the first message."}
      </p>
    </div>
  );
}
