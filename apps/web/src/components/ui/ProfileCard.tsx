import type { ReactNode } from "react";
import Avatar from "./Avatar";

export default function ProfileCard({
  id,
  name,
  username,
  avatarUrl,
  bannerUrl,
  bio,
  joinedDate,
  children,
}: {
  id: string;
  name: string;
  username: string;
  avatarUrl?: string | null;
  bannerUrl?: string | null;
  bio?: string;
  joinedDate?: string;
  children?: ReactNode;
}) {
  return (
    <div className="ui-card flex w-full max-w-[320px] flex-col overflow-hidden text-text-primary">
      <div
        className="h-24 shrink-0 bg-surface-selected bg-cover bg-center"
        style={bannerUrl ? { backgroundImage: `url(${bannerUrl})` } : undefined}
      />
      <div className="px-4 pb-4 min-w-0">
        <Avatar
          id={id}
          name={name}
          imageUrl={avatarUrl}
          className="relative -mt-10 size-20 border-4 border-bg-elevated [&>span]:text-2xl"
        />
        <h2 className="mt-2 truncate text-lg font-semibold tracking-tight">{name}</h2>
        <p className="truncate text-sm text-text-muted">@{username}</p>
        {(bio || joinedDate) && (
          <div className="mt-4 space-y-3 border-t border-border-custom pt-4">
            {bio && (
              <div>
                <h3 className="text-xs font-semibold text-text-muted">About</h3>
                <p className="mt-1 whitespace-pre-wrap break-words text-sm leading-relaxed">
                  {bio}
                </p>
              </div>
            )}
            {joinedDate && (
              <div>
                <h3 className="text-xs font-semibold text-text-muted">Member since</h3>
                <p className="mt-1 text-sm">{joinedDate}</p>
              </div>
            )}
          </div>
        )}
        {children && <div className="mt-4 space-y-3">{children}</div>}
      </div>
    </div>
  );
}
