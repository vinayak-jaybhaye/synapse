import Image from "next/image";
import { Hash, Headphones, MessageCircle, Mic, Users, Video, Send, Smile } from "lucide-react";
import Avatar from "../ui/Avatar";

const messages = [
  {
    id: "demo-1",
    name: "Maya Chen",
    time: "10:24",
    text: "Hey everyone! The meetup is this Saturday.",
  },
  {
    id: "demo-2",
    name: "Jules Rivera",
    time: "10:26",
    text: "I’ll bring a few ideas for our next project.",
  },
  {
    id: "demo-3",
    name: "Alex Morgan",
    time: "10:28",
    text: "Sounds good! Let’s catch up in the lounge.",
  },
];

export default function ProductPreview({ compact = false }: { compact?: boolean }) {
  return (
    <div
      className="overflow-hidden rounded-2xl border border-border-custom bg-bg-primary shadow-xl"
      aria-label="Example of the Synapse workspace"
    >
      <div className="flex h-12 items-center gap-2 border-b border-border-custom bg-bg-secondary px-4">
        <Image src="/synapse-logo.svg" alt="" width={24} height={24} />
        <span className="text-xs font-semibold">The Commons</span>
        <div className="ml-auto flex items-center gap-1.5">
          <span className="size-2 rounded-full bg-success" />
          <span className="text-xs text-text-muted">Online</span>
        </div>
      </div>
      <div className="flex min-h-[320px]">
        <div className="hidden shrink-0 flex-col items-center gap-3 border-r border-border-custom bg-bg-tertiary px-2 py-4 sm:flex">
          {["The Commons", "Studio", "Arcade"].map((name, index) => (
            <Avatar
              key={name}
              id={name}
              name={name}
              className={`size-8 rounded-lg ${index === 0 ? "ring-2 ring-accent-border ring-offset-2 ring-offset-bg-tertiary" : ""}`}
            />
          ))}
        </div>
        <div className="hidden w-32 shrink-0 space-y-4 border-r border-border-custom bg-bg-secondary p-3 min-[460px]:block">
          <div className="space-y-1.5">
            <p className="text-xs font-medium text-text-muted">Text channels</p>
            <div className="flex items-center gap-1.5 rounded-md bg-surface-selected p-2 text-xs font-medium text-accent-text">
              <Hash className="size-3.5" /> general
            </div>
            <div className="flex items-center gap-1.5 p-2 text-xs text-text-secondary">
              <Hash className="size-3.5" /> ideas
            </div>
          </div>
          <div className="space-y-2">
            <p className="text-xs font-medium text-text-muted">Voice channels</p>
            <div className="flex items-center gap-1.5 text-xs text-success">
              <Headphones className="size-3.5" /> Lounge
            </div>
            <div className="flex -space-x-1 pl-4">
              <Avatar id="demo-1" name="Maya Chen" className="size-6" />
              <Avatar id="demo-2" name="Jules Rivera" className="size-6" />
            </div>
          </div>
        </div>
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex min-h-12 items-center gap-2 border-b border-border-custom px-3">
            <Hash className="size-4 text-text-muted" />
            <span className="text-sm font-semibold">general</span>
            <Users className="ml-auto size-4 text-text-muted" />
          </div>
          <div className="flex flex-1 flex-col justify-center gap-4 p-3 sm:p-4">
            <div className="flex items-center gap-2 text-xxs text-text-muted">
              <span className="h-px flex-1 bg-border-custom" />
              Today
              <span className="h-px flex-1 bg-border-custom" />
            </div>
            {messages.slice(0, compact ? 2 : 3).map((message) => (
              <div key={message.id} className="flex items-start gap-2.5">
                <Avatar id={message.id} name={message.name} className="size-8" />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-x-2">
                    <span className="text-xs font-semibold">{message.name}</span>
                    <span className="text-xxs text-text-muted">{message.time}</span>
                  </div>
                  <p className="mt-0.5 text-xs leading-relaxed text-text-secondary">
                    {message.text}
                  </p>
                </div>
              </div>
            ))}
          </div>
          <div className="m-3 flex items-center gap-2 rounded-lg border border-border-custom bg-bg-elevated p-2.5 text-xs text-text-muted">
            <Smile className="size-4" />
            <span className="flex-1 truncate">Message #general</span>
            <Send className="size-4 text-accent-text" />
          </div>
        </div>
      </div>
      <div className="flex items-center justify-between gap-2 border-t border-border-custom bg-bg-secondary p-3">
        <div className="flex min-w-0 items-center gap-2">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-success/10 text-success">
            <Headphones className="size-4" />
          </span>
          <div className="min-w-0">
            <p className="text-xs font-semibold">Lounge</p>
            <p className="text-xxs text-success">Voice connected</p>
          </div>
        </div>
        <div className="flex gap-2">
          <span className="flex size-8 items-center justify-center rounded-lg bg-bg-tertiary text-text-secondary">
            <Mic className="size-4" />
          </span>
          <span className="flex size-8 items-center justify-center rounded-lg bg-bg-tertiary text-text-secondary">
            <Video className="size-4" />
          </span>
          <span className="flex size-8 items-center justify-center rounded-lg bg-surface-selected text-accent-text">
            <MessageCircle className="size-4" />
          </span>
        </div>
      </div>
    </div>
  );
}
