"use client";

import type { RefObject } from "react";
import * as Popover from "@radix-ui/react-popover";
import { Button } from "../ui/Button";
import EmptyState from "../ui/EmptyState";
import {
  useInbox,
  useMarkRead,
  useMarkAllRead,
  useDeleteNotification,
} from "../../services/query/useNotifications";
import {
  Bell,
  Check,
  Trash2,
  Loader2,
  MessageSquare,
  UserPlus,
  Heart,
  Users,
  AtSign,
} from "lucide-react";
import { NotificationModel } from "../../services/api/notifications";

function timeAgo(dateString: string) {
  const date = new Date(dateString);
  const seconds = Math.floor((new Date().getTime() - date.getTime()) / 1000);

  let interval = seconds / 31536000;
  if (interval > 1) return Math.floor(interval) + " years ago";
  interval = seconds / 2592000;
  if (interval > 1) return Math.floor(interval) + " months ago";
  interval = seconds / 86400;
  if (interval > 1) return Math.floor(interval) + "d ago";
  interval = seconds / 3600;
  if (interval > 1) return Math.floor(interval) + "h ago";
  interval = seconds / 60;
  if (interval > 1) return Math.floor(interval) + "m ago";
  return Math.floor(seconds) + "s ago";
}

interface InboxPopoverProps {
  open: boolean;
  onClose: () => void;
  anchorRef: RefObject<HTMLButtonElement | null>;
}

const getNotificationIcon = (type: number) => {
  switch (type) {
    case 1: // Mention
      return <AtSign className="h-4 w-4 text-accent-text" />;
    case 2: // Reply
      return <MessageSquare className="h-4 w-4 text-info" />;
    case 3: // Reaction
      return <Heart className="h-4 w-4 text-destructive" />;
    case 4: // Friend Request
      return <UserPlus className="h-4 w-4 text-success" />;
    case 5: // Friend Accepted
      return <Users className="h-4 w-4 text-success" />;
    default:
      return <Bell className="h-4 w-4 text-text-muted" />;
  }
};

const getNotificationText = (notif: NotificationModel): string => {
  if (typeof notif.metadata?.content === "string") return notif.metadata.content;

  switch (notif.type) {
    case 1:
      return "You were mentioned in a message";
    case 2:
      return "Someone replied to your message";
    case 3:
      return "Someone reacted to your message";
    case 4:
      return "You received a friend request";
    case 5:
      return "Your friend request was accepted";
    case 6:
      return "You received a server invite";
    case 7:
      return "You received a channel invite";
    case 8:
      return "You missed a call";
    default:
      return "New notification";
  }
};

export default function InboxPopover({ open, onClose, anchorRef }: InboxPopoverProps) {
  const { data: inbox, isLoading } = useInbox();
  const { mutate: markRead } = useMarkRead();
  const { mutate: markAllRead } = useMarkAllRead();
  const { mutate: deleteNotif } = useDeleteNotification();

  return (
    <Popover.Root
      open={open}
      onOpenChange={(value) => {
        if (!value) onClose();
      }}
    >
      <Popover.Anchor virtualRef={anchorRef as RefObject<HTMLButtonElement>} />
      <Popover.Portal>
        <Popover.Content
          align="end"
          side="bottom"
          sideOffset={8}
          collisionPadding={12}
          className="z-[70] flex w-[min(380px,calc(100vw-24px))] max-h-[min(500px,var(--radix-popover-content-available-height))] flex-col overflow-hidden rounded-xl border border-border-custom bg-bg-elevated shadow-lg"
          aria-label="Notification inbox"
          onInteractOutside={(event) => {
            if (anchorRef.current?.contains(event.target as Node)) event.preventDefault();
          }}
        >
          <div className="flex items-center justify-between p-4 border-b border-border-custom shrink-0">
            <h3 className="ui-heading">Inbox</h3>
            <div className="flex gap-2">
              <Button variant="ghost" compact onClick={() => markAllRead()}>
                <Check className="size-4" /> Mark all read
              </Button>
            </div>
          </div>

          <div className="flex-1 overflow-y-auto min-h-[100px] max-h-[400px]">
            {isLoading ? (
              <div className="flex justify-center items-center h-32">
                <Loader2 className="h-6 w-6 text-accent-text animate-spin" />
              </div>
            ) : !inbox || inbox.length === 0 ? (
              <EmptyState
                icon={Bell}
                title="You’re all caught up"
                description="New notifications will appear here."
                className="py-8"
              />
            ) : (
              <div className="flex flex-col">
                {inbox.map((notif: NotificationModel) => (
                  <div
                    key={notif.id}
                    className={`flex gap-3 p-3 border-b border-border-custom/50 hover:bg-bg-tertiary transition-colors cursor-pointer group ${
                      !notif.is_read ? "bg-accent/10" : ""
                    }`}
                    onClick={() => {
                      if (!notif.is_read) markRead(notif.id);
                      // Optionally navigate based on notif.reference_type and notif.reference_id
                      // onClose();
                    }}
                  >
                    <div className="shrink-0 mt-1">{getNotificationIcon(notif.type)}</div>

                    <div className="flex-1 min-w-0">
                      <div className="flex items-start justify-between gap-2">
                        <p
                          className={`text-sm ${!notif.is_read ? "font-semibold text-text-primary" : "text-text-secondary"}`}
                        >
                          {getNotificationText(notif)}
                        </p>
                        <button
                          onClick={(e) => {
                            e.stopPropagation();
                            deleteNotif(notif.id);
                          }}
                          className="ui-icon-button size-8 text-destructive hover:text-destructive"
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      </div>
                      <span className="text-xs text-text-muted mt-1 block">
                        {timeAgo(notif.created_at)}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
