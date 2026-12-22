"use client";

import { Member } from "../../types";

import React, { useState } from "react";
import { useGuildStore } from "../../store/guild-store";
import { useMembers } from "../../services/query/useMembers";
import { useRoles } from "../../services/query/useRoles";
import { useGuilds } from "../../services/query/useGuilds";
import { useAuthStore } from "../../store/auth-store";
import { Crown, VolumeX, Shield, Loader2, X, Users } from "lucide-react";
import UserProfilePopover from "../../features/profile/components/UserProfilePopover";
import MemberContextMenu from "./MemberContextMenu";
import Avatar from "../ui/Avatar";
import { IconButton } from "../ui/Button";
import { usePresenceStore } from "../../store/presence-store";
import { gateway } from "../../features/realtime/gateway";

const getRoleColorHex = (colorNum?: number) => {
  if (!colorNum) return "#94a3b8"; // default gray
  return "#" + colorNum.toString(16).padStart(6, "0");
};

interface MembersSidebarProps {
  onClose?: () => void;
}

export default function MembersSidebar({ onClose }: MembersSidebarProps = {}) {
  const activeGuildId = useGuildStore((s) => s.activeGuildId);
  const guildHydration = useGuildStore((s) => s.guildHydration);
  const setGuildHydration = useGuildStore((s) => s.setGuildHydration);
  const { guilds } = useGuilds();
  const {
    infiniteMembers: members,
    infiniteError,
    infiniteIsLoading,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useMembers(activeGuildId || undefined);
  const { roles } = useRoles(activeGuildId || undefined);
  const { user } = useAuthStore();
  const statuses = usePresenceStore((s) => s.statuses);
  const [contextMenu, setContextMenu] = useState<{
    x: number;
    y: number;
    member: Member;
  } | null>(null);

  const currentMember = members.find((m) => m.user_id === user?.id);
  const currentUserRoles = currentMember?.roles || [];

  const observerRef = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    if (!activeGuildId) return;
    const hydration = guildHydration[activeGuildId];
    if (hydration === "none" || !hydration) {
      setGuildHydration(activeGuildId, "pending");
      gateway.requestGuildPresence(activeGuildId);
    }
  }, [activeGuildId, guildHydration, setGuildHydration]);

  React.useEffect(() => {
    const observerTarget = observerRef.current;
    if (!observerTarget || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting && hasNextPage && !isFetchingNextPage) {
          fetchNextPage();
        }
      },
      { threshold: 0.1 },
    );

    observer.observe(observerTarget);
    return () => observer.unobserve(observerTarget);
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, members.length]);

  const activeGuild = guilds.find((g) => g.id === activeGuildId);

  if (!activeGuildId || !activeGuild) {
    return null;
  }

  // 1. Sort roles by position DESC (excluding default @everyone role) and only HOISTED
  const sortedRoles = [...roles]
    .filter((r) => !r.is_default && r.is_hoisted)
    .sort((a, b) => b.position - a.position);

  // 2. Map members to their highest role
  const getMemberHighestRole = (m: Member) => {
    const userRoleIds = m.roles || [];
    if (userRoleIds.length === 0) return null;

    // Find the role with the highest position
    let highestRole = null;
    for (const roleId of userRoleIds) {
      const r = roles.find((role) => role.id === roleId && !role.is_default && role.is_hoisted);
      if (r) {
        if (!highestRole || r.position > highestRole.position) {
          highestRole = r;
        }
      }
    }
    return highestRole;
  };

  // Group members
  const groupedMembers: Record<string, Member[]> = {};
  const onlineMembers: Member[] = []; // No roles
  const offlineMembers: Member[] = [];

  // Extendable online status checker (placeholder for websocket connection)
  const isOnline = (userId: string) => {
    return statuses[userId] === "online";
  };

  members.forEach((m) => {
    if (isOnline(m.user_id)) {
      const highestRole = getMemberHighestRole(m);
      if (highestRole) {
        if (!groupedMembers[highestRole.id]) {
          groupedMembers[highestRole.id] = [];
        }
        groupedMembers[highestRole.id].push(m);
      } else {
        onlineMembers.push(m);
      }
    } else {
      offlineMembers.push(m);
    }
  });

  const renderMember = (m: Member, roleColor?: string) => {
    const isOwner = m.user_id === activeGuild.owner_id;
    return (
      <UserProfilePopover key={m.user_id} userId={m.user_id} side="left" align="start">
        <button
          type="button"
          onContextMenu={(event) => {
            event.preventDefault();
            event.stopPropagation();
            setContextMenu({ x: event.clientX, y: event.clientY, member: m });
          }}
          className="ui-nav-row py-1.5 text-left group"
        >
          <Avatar
            id={m.user_id}
            name={m.nickname || m.display_name || m.username}
            mediaKey={m.avatar_key}
            status={isOnline(m.user_id) ? "online" : "offline"}
            className="size-9"
          />
          <div className="flex flex-col min-w-0">
            <span
              style={{ color: roleColor || "inherit" }}
              className="text-sm font-medium text-text-primary truncate flex items-center gap-1.5"
            >
              <span className="truncate">{m.nickname || m.display_name || m.username}</span>
              {isOwner && (
                <span title="Server Owner">
                  <Crown className="h-3.5 w-3.5 text-warning shrink-0" />
                </span>
              )}
            </span>
            <span className="text-xs text-text-muted truncate">@{m.username}</span>
          </div>

          {m.is_muted && <VolumeX className="h-3 w-3 text-destructive shrink-0 ml-auto" />}
        </button>
      </UserProfilePopover>
    );
  };

  return (
    <div className="flex-1 flex flex-col h-full bg-bg-secondary overflow-hidden">
      <header className="ui-panel-header justify-between px-3">
        <div className="flex min-w-0 items-center gap-2">
          <Users className="size-4 text-text-muted" />
          <h2 className="text-sm font-semibold">Members</h2>
          <span className="rounded-md bg-bg-tertiary px-1.5 py-0.5 text-xs text-text-muted">
            {members.length}
            {hasNextPage ? "+" : ""}
          </span>
        </div>
        {onClose && (
          <IconButton label="Close members" onClick={onClose}>
            <X className="size-5" />
          </IconButton>
        )}
      </header>
      <div className="flex-1 p-2.5 space-y-5 overflow-y-auto">
        {/* Group by Roles */}
        {sortedRoles.map((role) => {
          const roleMembers = groupedMembers[role.id] || [];
          if (roleMembers.length === 0) return null;

          const roleColor = getRoleColorHex(role.color);

          return (
            <div key={role.id} className="space-y-1">
              <h3
                style={{ color: roleColor }}
                className="text-xs font-semibold px-2 flex items-center gap-1.5 select-none"
              >
                <Shield className="h-3 w-3" />
                <span>
                  {role.name} — {roleMembers.length}
                </span>
              </h3>
              <div className="space-y-0.5">
                {roleMembers.map((m) => renderMember(m, roleColor))}
              </div>
            </div>
          );
        })}

        {/* Group "Online" (no roles or default only) */}
        {onlineMembers.length > 0 && (
          <div className="space-y-1">
            <h3 className="text-text-muted text-xs font-semibold px-2 select-none">
              Online — {onlineMembers.length}
            </h3>
            <div className="space-y-0.5">{onlineMembers.map((m) => renderMember(m))}</div>
          </div>
        )}

        {infiniteError && (
          <div className="text-destructive text-xs p-2">
            Error: {(infiniteError as Error).message}
          </div>
        )}

        {/* Group Offline */}
        {offlineMembers.length > 0 && (
          <div className="space-y-1">
            <h3 className="text-text-muted text-xs font-semibold px-2 select-none">
              Offline — {offlineMembers.length}
            </h3>
            <div className="space-y-0.5">{offlineMembers.map((m) => renderMember(m))}</div>
          </div>
        )}

        {/* Infinite Scroll Trigger */}
        {hasNextPage && (
          <div ref={observerRef} className="h-8 flex items-center justify-center py-2">
            {isFetchingNextPage ? (
              <Loader2 className="h-5 w-5 text-accent-text animate-spin" />
            ) : null}
          </div>
        )}

        {members.length === 0 && !infiniteIsLoading && (
          <div className="text-center text-text-muted text-xs py-8">No members in this server</div>
        )}

        {infiniteIsLoading && (
          <div className="flex justify-center py-8">
            <Loader2 className="h-6 w-6 text-accent-text animate-spin" />
          </div>
        )}
        {contextMenu && (
          <MemberContextMenu
            x={contextMenu.x}
            y={contextMenu.y}
            member={contextMenu.member}
            guildId={activeGuildId}
            guildOwnerId={activeGuild.owner_id}
            currentUserId={user?.id || ""}
            currentUserPermissions={activeGuild.permissions}
            currentUserRoles={currentUserRoles}
            allRoles={roles}
            onClose={() => setContextMenu(null)}
          />
        )}
      </div>
    </div>
  );
}
