/* eslint-disable @next/next/no-img-element */
import { communityTone } from "../../lib/appearance";
import { getMediaUrl } from "../../lib/media";
import { cn, getInitials } from "../../lib/utils";

interface AvatarProps {
  id: string;
  name: string;
  mediaKey?: string | null;
  imageUrl?: string | null;
  status?: "online" | "offline";
  className?: string;
  initialsLength?: number;
}

export default function Avatar({
  id,
  name,
  mediaKey,
  imageUrl,
  status,
  className,
  initialsLength = 2,
}: AvatarProps) {
  const src = imageUrl || (mediaKey ? getMediaUrl(mediaKey) : undefined);
  return (
    <span
      className={cn(
        "relative inline-flex size-10 shrink-0 items-center justify-center rounded-full",
        className,
      )}
    >
      <span
        className={cn(
          "community-avatar flex size-full items-center justify-center overflow-hidden rounded-[inherit] text-xs font-semibold",
          communityTone(id),
        )}
        aria-hidden="true"
      >
        {src ? (
          <img src={src} alt="" className="size-full object-cover" />
        ) : (
          getInitials(name.trim() || "?", initialsLength)
        )}
      </span>
      {status && (
        <span
          title={status === "online" ? "Online" : "Offline"}
          className={cn(
            "absolute bottom-0 right-0 size-3 rounded-full border-2 border-bg-secondary",
            status === "online" ? "bg-success" : "bg-text-muted",
          )}
        />
      )}
    </span>
  );
}
