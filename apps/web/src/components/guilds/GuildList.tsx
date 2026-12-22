"use client";

import Image from "next/image";
import { Compass, Plus } from "lucide-react";
import { useGuilds } from "../../services/query/useGuilds";
import { useGuildStore } from "../../store/guild-store";
import { useChannelStore } from "../../store/channel-store";
import { useUIStore } from "../../store/ui-store";
import { useAuthStore } from "../../store/auth-store";
import Avatar from "../ui/Avatar";
import { IconButton } from "../ui/Button";
import { cn } from "../../lib/utils";

const tileClass =
  "relative flex size-11 shrink-0 items-center justify-center rounded-xl transition-colors hover:bg-surface-hover";

export default function GuildList({ showAccount }: { showAccount: boolean }) {
  const { guilds } = useGuilds();
  const { activeGuildId, selectGuild } = useGuildStore();
  const user = useAuthStore((s) => s.user);
  const select = (id: string | null) => {
    if (id !== activeGuildId || id === null) {
      selectGuild(id);
      useChannelStore.getState().selectChannel(null);
    }
  };
  return (
    <nav
      className="flex min-h-0 flex-1 flex-col items-center gap-3 w-full"
      aria-label="Community navigation"
    >
      <button
        type="button"
        onClick={() => select(null)}
        aria-label="Direct messages"
        title="Direct messages"
        aria-current={activeGuildId === null ? "page" : undefined}
        className={cn(
          tileClass,
          activeGuildId === null &&
            "ring-2 ring-accent-border ring-offset-2 ring-offset-bg-tertiary",
        )}
      >
        <Image src="/synapse-logo.svg" alt="" width={44} height={44} className="rounded-xl" />
      </button>
      <div className="h-px w-8 shrink-0 bg-border-custom" aria-hidden="true" />
      <div className="flex min-h-0 flex-1 w-full flex-col items-center gap-2.5 overflow-y-auto px-2 py-1 no-scrollbar">
        {guilds.map((guild) => {
          const selected = guild.id === activeGuildId;
          return (
            <button
              type="button"
              key={guild.id}
              onClick={() => select(guild.id)}
              title={guild.name}
              aria-label={guild.name}
              aria-current={selected ? "page" : undefined}
              className={cn(
                tileClass,
                selected && "ring-2 ring-accent-border ring-offset-2 ring-offset-bg-tertiary",
              )}
            >
              <Avatar
                id={guild.id}
                name={guild.name}
                mediaKey={guild.icon_key}
                className="size-11 rounded-xl"
              />
              {selected && (
                <span
                  className="absolute -left-2.5 h-7 w-1 rounded-r bg-accent"
                  aria-hidden="true"
                />
              )}
            </button>
          );
        })}
      </div>
      <div className="flex shrink-0 flex-col items-center gap-2 pb-1">
        <IconButton
          label="Create a server"
          onClick={() => useUIStore.getState().setShowCreateGuild(true)}
          className="size-11 border border-border-custom bg-bg-secondary text-text-secondary"
        >
          <Plus className="size-5" />
        </IconButton>
        <IconButton
          label="Join a server"
          onClick={() => useUIStore.getState().setShowJoinGuild(true)}
          className="size-11 border border-border-custom bg-bg-secondary text-text-secondary"
        >
          <Compass className="size-5" />
        </IconButton>
        {showAccount && (
          <>
            <div className="my-1 h-px w-8 bg-border-custom" aria-hidden="true" />
            <button
              type="button"
              onClick={() => useUIStore.getState().setShowSettings(true)}
              aria-label="User settings"
              title="User settings"
              className="rounded-full hover:ring-2 hover:ring-accent-border ring-offset-2 ring-offset-bg-tertiary"
            >
              <Avatar
                id={user?.id || "account"}
                name={user?.display_name || user?.username || "Account"}
                mediaKey={user?.avatar_key}
                className="size-10"
              />
            </button>
          </>
        )}
      </div>
    </nav>
  );
}
