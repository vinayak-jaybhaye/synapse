"use client";

import { useState } from "react";
import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import {
  ArrowLeft,
  ChevronDown,
  ChevronRight,
  Hash,
  Lock,
  MessageCircle,
  MoreHorizontal,
  Plus,
  Search,
  Settings,
  UserPlus,
  Volume2,
  X,
} from "lucide-react";
import { ConnectionState } from "livekit-client";
import { useGuildStore } from "../../store/guild-store";
import { useChannelStore } from "../../store/channel-store";
import { useUIStore } from "../../store/ui-store";
import { useAuthStore } from "../../store/auth-store";
import { usePresenceStore } from "../../store/presence-store";
import { useGuilds } from "../../services/query/useGuilds";
import { useChannels } from "../../services/query/useChannels";
import { useDMs } from "../../services/query/useDMs";
import { useChannelPermissions, useGuildPermissions } from "../../hooks/usePermissions";
import { Channel, PermissionFlags, hasPermission } from "../../types";
import { getMediaUrl } from "../../lib/media";
import { cn } from "../../lib/utils";
import { useVoiceStore } from "../../features/voice/voiceStore";
import VoiceConnection from "../voice/VoiceConnection";
import VoiceDeviceSettings from "../voice/VoiceDeviceSettings";
import VoiceParticipantsList from "../voice/VoiceParticipantsList";
import Avatar from "../ui/Avatar";
import { Button, IconButton } from "../ui/Button";
import EmptyState from "../ui/EmptyState";

function ChannelItem({
  channel,
  selected,
  onSelect,
}: {
  channel: Channel;
  selected: boolean;
  onSelect: (channel: Channel) => void;
}) {
  const { canViewChannel, canManageChannels, canConnect } = useChannelPermissions(
    channel.permissions,
  );
  const joined = useVoiceStore((s) => s.activeChannelId === channel.id);
  const transition = useVoiceStore((s) => (joined ? s.transition : null));
  const connected = useVoiceStore(
    (s) => joined && s.connectionState === ConnectionState.Connected && !s.transition,
  );
  const isVoice = channel.type === 1;
  const Icon = isVoice ? Volume2 : Hash;
  if (!canViewChannel && channel.id !== "private-placeholder") return null;

  return (
    <div>
      <div
        className={cn(
          "group relative flex items-center rounded-lg",
          selected && "bg-surface-selected",
        )}
      >
        <button
          type="button"
          onClick={() => onSelect(channel)}
          aria-current={selected ? "page" : undefined}
          className={cn(
            "ui-nav-row min-w-0 flex-1 text-left",
            selected && "text-accent-text",
            canManageChannels && "pr-1",
          )}
        >
          <Icon
            className={cn(
              "size-[18px] shrink-0",
              connected
                ? "text-success"
                : joined
                  ? "text-warning"
                  : selected
                    ? "text-accent-text"
                    : "text-text-muted",
            )}
          />
          <span className="min-w-0 flex-1 truncate">{channel.name}</span>
          {((isVoice && !canConnect) || channel.id === "private-placeholder") && (
            <Lock className="size-3.5 shrink-0 text-text-muted" />
          )}
          {connected && <span className="text-xs font-medium text-success">Live</span>}
          {transition && (
            <span className="text-xs text-warning">
              {transition === "joining" ? "Joining" : "Leaving"}
            </span>
          )}
        </button>
        {canManageChannels && (
          <IconButton
            label={`Settings for ${channel.name}`}
            className="size-8 mr-0.5 opacity-100 lg:opacity-0 lg:group-hover:opacity-100 lg:group-focus-within:opacity-100"
            onClick={() => {
              useUIStore.getState().setActiveChannelSettingsId(channel.id);
              useUIStore.getState().setShowChannelSettings(true);
            }}
          >
            <Settings className="size-4" />
          </IconButton>
        )}
      </div>
      {isVoice && <VoiceParticipantsList channelId={channel.id} />}
    </div>
  );
}

function NavigationSection({
  title,
  children,
  collapsed,
  onToggle,
  onAdd,
}: {
  title: string;
  children: React.ReactNode;
  collapsed?: boolean;
  onToggle?: () => void;
  onAdd?: () => void;
}) {
  return (
    <section className="space-y-1">
      <div className="flex min-h-8 items-center justify-between gap-2 pl-2">
        {onToggle ? (
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={!collapsed}
            className="ui-section-label flex min-w-0 items-center gap-1.5 hover:text-text-primary"
          >
            {collapsed ? (
              <ChevronRight className="size-3.5 shrink-0" />
            ) : (
              <ChevronDown className="size-3.5 shrink-0" />
            )}
            <span className="truncate">{title}</span>
          </button>
        ) : (
          <h2 className="ui-section-label">{title}</h2>
        )}
        {onAdd && (
          <IconButton label={`Add to ${title}`} onClick={onAdd} className="size-7">
            <Plus className="size-4" />
          </IconButton>
        )}
      </div>
      {!collapsed && <div className="space-y-0.5">{children}</div>}
    </section>
  );
}

interface ChannelSidebarProps {
  onChannelClick?: () => void;
  collapseButton?: React.ReactNode;
}

export default function ChannelSidebar({ onChannelClick, collapseButton }: ChannelSidebarProps) {
  const { guilds } = useGuilds();
  const activeGuildId = useGuildStore((s) => s.activeGuildId);
  const { activeChannelId, selectChannel } = useChannelStore();
  const user = useAuthStore((s) => s.user);
  const statuses = usePresenceStore((s) => s.statuses);
  const {
    channels,
    isLoading: channelsLoading,
    error: channelsError,
  } = useChannels(activeGuildId || undefined);
  const { dms, isLoading: dmsLoading } = useDMs();
  const activeVoiceChannelId = useVoiceStore((s) => s.activeChannelId);
  const [collapsedCategories, setCollapsedCategories] = useState<Record<string, boolean>>({});
  const [query, setQuery] = useState("");
  const guild = guilds.find((item) => item.id === activeGuildId);
  const permissions = useGuildPermissions(guild?.permissions);
  const canOpenSettings =
    permissions.canManageGuild ||
    permissions.canManageRoles ||
    permissions.canKickMembers ||
    permissions.canBanMembers ||
    permissions.canViewAuditLog;
  const search = query.trim().toLowerCase();
  const matches = (name: string) => name.toLowerCase().includes(search);
  const matchesChannel = (channel: Channel) =>
    matches(channel.name) ||
    channels.some((parent) => parent.id === channel.parent_channel_id && matches(parent.name));
  const available = channels.filter(
    (channel) =>
      (channel.type === 0 || channel.type === 1) &&
      (hasPermission(channel.permissions, PermissionFlags.VIEW_CHANNEL) ||
        channel.id === "private-placeholder"),
  );
  const visible = available.filter(matchesChannel);
  const createChannel = permissions.canManageChannels
    ? () => useUIStore.getState().setShowCreateChannel(true)
    : undefined;
  const directMessages = dms.filter(
    (dm) =>
      matches(dm.recipient.display_name || dm.recipient.username) || matches(dm.recipient.username),
  );

  const select = (channelId: string | null) => {
    selectChannel(channelId);
    onChannelClick?.();
  };
  const handleSelect = (channel: Channel) => select(channel.id);
  const openSettings = () => {
    const tab = permissions.canManageGuild
      ? "overview"
      : permissions.canManageRoles
        ? "roles"
        : permissions.canKickMembers || permissions.canBanMembers
          ? "members"
          : "audit_logs";
    useUIStore.getState().setGuildSettingsTab(tab);
    useUIStore.getState().setShowGuildSettings(true);
  };

  const renderChannels = (items: Channel[]) =>
    items.map((channel) => (
      <ChannelItem
        key={channel.id}
        channel={channel}
        selected={activeChannelId === channel.id}
        onSelect={handleSelect}
      />
    ));

  return (
    <aside
      className="flex h-full min-h-0 w-full flex-col bg-bg-secondary"
      aria-label={guild ? `${guild.name} channels` : "Direct messages"}
    >
      <header className="ui-panel-header @container pl-3 pr-2 gap-1">
        {onChannelClick && (
          <IconButton label="Back to conversation" onClick={onChannelClick} className="size-8">
            <ArrowLeft className="size-5" />
          </IconButton>
        )}
        <div className="hidden @[260px]:block shrink-0 mr-1">
          {guild ? (
            <Avatar
              id={guild.id}
              name={guild.name}
              mediaKey={guild.icon_key}
              className="size-8 rounded-lg"
            />
          ) : (
            <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-surface-selected text-accent-text">
              <MessageCircle className="size-5" />
            </span>
          )}
        </div>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-sm font-semibold text-text-primary">
            {guild?.name || "Direct messages"}
          </h1>
          <p className="truncate text-xs text-text-muted">
            {guild ? "Community" : "Conversations"}
          </p>
        </div>
        {guild && (permissions.canCreateInstantInvite || createChannel || canOpenSettings) && (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <IconButton label="Community actions">
                <MoreHorizontal className="size-5" />
              </IconButton>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content align="end" sideOffset={6} className="ui-menu">
                {permissions.canCreateInstantInvite && (
                  <DropdownMenu.Item
                    className="ui-menu-item"
                    onSelect={() => useUIStore.getState().setShowInviteModal(true)}
                  >
                    <UserPlus className="size-4" /> Invite people
                  </DropdownMenu.Item>
                )}
                {createChannel && (
                  <DropdownMenu.Item className="ui-menu-item" onSelect={createChannel}>
                    <Plus className="size-4" /> Create channel
                  </DropdownMenu.Item>
                )}
                {canOpenSettings && (
                  <DropdownMenu.Item className="ui-menu-item" onSelect={openSettings}>
                    <Settings className="size-4" /> Server settings
                  </DropdownMenu.Item>
                )}
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        )}
        {!guild && (
          <IconButton
            label="New direct message"
            onClick={() => useUIStore.getState().setShowCreateDM(true)}
          >
            <Plus className="size-5" />
          </IconButton>
        )}
        {collapseButton}
      </header>

      {guild?.banner_key && (
        <div
          className="mx-3 mt-3 h-20 shrink-0 rounded-lg bg-cover bg-center"
          style={{ backgroundImage: `url(${getMediaUrl(guild.banner_key)})` }}
        />
      )}
      <div className="relative mx-3 mt-4 mb-2 shrink-0">
        <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-text-muted" />
        <input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          aria-label={guild ? "Filter channels" : "Filter conversations"}
          placeholder={guild ? "Find a channel" : "Find a conversation"}
          className="ui-input min-h-9 bg-bg-tertiary pl-9 pr-8 text-xs"
        />
        {query && (
          <IconButton
            label="Clear search"
            onClick={() => setQuery("")}
            className="absolute right-1 top-1/2 size-7 -translate-y-1/2"
          >
            <X className="size-4" />
          </IconButton>
        )}
      </div>

      <nav
        className="min-h-0 flex-1 overflow-y-auto px-2.5 pt-1 pb-4 space-y-4"
        aria-label="Conversations"
      >
        {guild ? (
          channelsLoading ? (
            <div role="status" className="space-y-3 px-2 py-4">
              {[1, 2, 3, 4].map((item) => (
                <div key={item} className="h-8 rounded-lg animate-pulse bg-surface-hover" />
              ))}
              <span className="sr-only">Loading channels</span>
            </div>
          ) : channelsError ? (
            <EmptyState
              icon={Hash}
              title="Channels unavailable"
              description="Try again in a moment."
            />
          ) : available.length === 0 ? (
            <EmptyState
              icon={Hash}
              title="No channels yet"
              description={
                createChannel
                  ? "Create your first channel to start a conversation."
                  : "Channels will appear when you have access."
              }
            >
              {createChannel && (
                <Button variant="primary" compact onClick={createChannel}>
                  Create channel
                </Button>
              )}
            </EmptyState>
          ) : (
            <>
              {visible.filter((channel) => channel.type === 0 && !channel.parent_channel_id)
                .length > 0 && (
                <NavigationSection title="Text channels" onAdd={createChannel}>
                  {renderChannels(
                    visible.filter((channel) => channel.type === 0 && !channel.parent_channel_id),
                  )}
                </NavigationSection>
              )}
              {visible.filter((channel) => channel.type === 1 && !channel.parent_channel_id)
                .length > 0 && (
                <NavigationSection title="Voice channels" onAdd={createChannel}>
                  {renderChannels(
                    visible.filter((channel) => channel.type === 1 && !channel.parent_channel_id),
                  )}
                </NavigationSection>
              )}
              {channels
                .filter((channel) => channel.type === 2)
                .map((category) => {
                  const items = visible.filter(
                    (channel) => channel.parent_channel_id === category.id,
                  );
                  if (search && !items.length) return null;
                  return (
                    <NavigationSection
                      key={category.id}
                      title={category.name}
                      collapsed={!search && !!collapsedCategories[category.id]}
                      onToggle={() =>
                        setCollapsedCategories((current) => ({
                          ...current,
                          [category.id]: !current[category.id],
                        }))
                      }
                      onAdd={createChannel}
                    >
                      {items.length ? (
                        renderChannels(items)
                      ) : (
                        <p className="px-3 py-2 text-xs text-text-muted">No channels</p>
                      )}
                    </NavigationSection>
                  );
                })}
              {search && !visible.length && (
                <p className="px-3 py-6 text-center text-sm text-text-muted">
                  No matching channels
                </p>
              )}
            </>
          )
        ) : (
          <>
            {!search && (
              <button
                type="button"
                className="ui-nav-row"
                aria-current={!activeChannelId ? "page" : undefined}
                onClick={() => select(null)}
              >
                <MessageCircle className="size-[18px] text-text-muted" /> Overview
              </button>
            )}
            <NavigationSection
              title="Direct messages"
              onAdd={() => useUIStore.getState().setShowCreateDM(true)}
            >
              {dmsLoading ? (
                <p className="p-3 text-xs text-text-muted">Loading conversations…</p>
              ) : (
                directMessages.map(({ recipient, channel_id }) => (
                  <button
                    key={channel_id}
                    type="button"
                    className="ui-nav-row py-1.5 text-left"
                    aria-current={activeChannelId === channel_id ? "page" : undefined}
                    onClick={() => select(channel_id)}
                  >
                    <Avatar
                      id={recipient.id}
                      name={recipient.display_name || recipient.username}
                      mediaKey={recipient.avatar_key}
                      status={statuses[recipient.id] === "online" ? "online" : undefined}
                      className="size-8"
                    />
                    <span className="min-w-0 flex-1 truncate">
                      {recipient.display_name || recipient.username}
                    </span>
                  </button>
                ))
              )}
              {!dmsLoading && !directMessages.length && (
                <p className="px-3 py-4 text-xs leading-relaxed text-text-muted">
                  {search
                    ? "No matching conversations"
                    : "Start a direct message to connect with someone."}
                </p>
              )}
            </NavigationSection>
          </>
        )}
      </nav>

      {activeVoiceChannelId && <VoiceConnection />}
      <footer className="flex min-h-16 shrink-0 items-center gap-2 border-t border-border-custom px-3">
        <button
          type="button"
          onClick={() => useUIStore.getState().setShowSettings(true)}
          className="flex min-w-0 flex-1 items-center gap-2 rounded-lg p-1 text-left hover:bg-surface-hover"
          aria-label="Account settings"
        >
          <Avatar
            id={user?.id || "account"}
            name={user?.display_name || user?.username || "Account"}
            mediaKey={user?.avatar_key}
            status="online"
            className="size-9"
          />
          <div className="min-w-0 flex-1">
            <p className="truncate font-medium text-text-primary">
              {user?.display_name || user?.username || "Your account"}
            </p>
            <p className="truncate text-xs text-text-muted">Online</p>
          </div>
        </button>
        <VoiceDeviceSettings />
      </footer>
    </aside>
  );
}
