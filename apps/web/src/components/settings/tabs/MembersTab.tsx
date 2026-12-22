"use client";

import ConfirmActionDialog, { type ConfirmAction } from "../../ui/ConfirmActionDialog";

import React, { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useGuildStore } from "../../../store/guild-store";
import { useMembers, membersKeys } from "../../../services/query/useMembers";
import { useRoles } from "../../../services/query/useRoles";
import { useGuilds } from "../../../services/query/useGuilds";
import { useAuthStore } from "../../../store/auth-store";
import { useGuildPermissions } from "../../../hooks/usePermissions";
import { useBans, bansKeys } from "../../../services/query/useBans";
import { guildsApi } from "../../../services/api/guilds";
import { getRoleColorHex } from "../../../lib/utils";
import { normalizeError } from "../../../lib/api";
import { useUIStore } from "../../../store/ui-store";
import { Search, UserMinus, Ban, Volume2, VolumeX, ShieldCheck } from "lucide-react";

export default function MembersTab() {
  const queryClient = useQueryClient();
  const { activeGuildId } = useGuildStore();
  const { guilds } = useGuilds();
  const { user } = useAuthStore();

  const activeGuild = guilds.find((g) => g.id === activeGuildId);
  const { canKickMembers, canBanMembers, canManageRoles } = useGuildPermissions(
    activeGuild?.permissions,
  );
  const requesterIsOwner = user?.id === activeGuild?.owner_id;

  const { members, assignRole, unassignRole } = useMembers(activeGuildId || undefined);
  const { roles } = useRoles(activeGuildId || undefined);
  const { bans, unbanMember } = useBans(activeGuildId || undefined);

  const [currentSubTab, setCurrentSubTab] = useState<"all" | "muted" | "banned">("all");
  const [memberSearch, setMemberSearch] = useState("");
  const [activeMemberDropdown, setActiveMemberDropdown] = useState<string | null>(null);

  const currentMember = members.find((m) => m.user_id === user?.id);
  const currentUserRoles = currentMember?.roles || [];

  // Compute hierarchies
  const getHighestRolePosition = (roleIds: string[]) => {
    if (roleIds.length === 0) return -1;
    let maxPos = -1;
    for (const rId of roleIds) {
      const r = roles.find((role) => role.id === rId);
      if (r && r.position > maxPos) {
        maxPos = r.position;
      }
    }
    return maxPos;
  };

  const requesterHighestRolePos = getHighestRolePosition(currentUserRoles);

  const canManageTarget = (targetUserId: string, targetRoles: string[]) => {
    if (requesterIsOwner) return true;
    if (targetUserId === activeGuild?.owner_id) return false;
    if (targetUserId === user?.id) return false;
    const targetHighestRolePos = getHighestRolePosition(targetRoles);
    return requesterHighestRolePos > targetHighestRolePos;
  };

  const handleAssignRole = async (userId: string, roleId: string) => {
    try {
      await assignRole({ userId, roleId });
      setActiveMemberDropdown(null);
    } catch (err: unknown) {
      useUIStore.getState().showToast(normalizeError(err).message, "error");
    }
  };

  const handleUnassignRole = async (userId: string, roleId: string) => {
    try {
      await unassignRole({ userId, roleId });
    } catch (err: unknown) {
      useUIStore.getState().showToast(normalizeError(err).message, "error");
    }
  };

  const [confirmAction, setConfirmAction] = React.useState<ConfirmAction | null>(null);
  const handleKick = (targetUserId: string, username: string) =>
    setConfirmAction({
      title: `Remove @${username}?`,
      description: "This member will be removed from the server.",
      confirmLabel: "Remove member",
      run: async () => {
        await guildsApi.kickMember(activeGuildId!, targetUserId);
        await queryClient.invalidateQueries({ queryKey: membersKeys.list(activeGuildId || "") });
      },
    });
  const handleBan = (targetUserId: string, username: string) =>
    setConfirmAction({
      title: `Ban @${username}?`,
      description: "This member will be removed and prevented from rejoining.",
      confirmLabel: "Ban member",
      withReason: true,
      run: async (reason) => {
        await guildsApi.banMember(activeGuildId!, targetUserId, reason || undefined);
        await queryClient.invalidateQueries({ queryKey: membersKeys.list(activeGuildId || "") });
        await queryClient.invalidateQueries({ queryKey: bansKeys.list(activeGuildId || "") });
      },
    });
  const handleUnban = (targetUserId: string, username: string) =>
    setConfirmAction({
      title: `Lift ban for @${username}?`,
      description: "This person will be able to join the server again.",
      confirmLabel: "Lift ban",
      variant: "primary",
      run: async () => {
        await unbanMember(targetUserId);
        await queryClient.invalidateQueries({ queryKey: bansKeys.list(activeGuildId || "") });
      },
    });

  const handleMuteToggle = async (targetUserId: string, currentMute: boolean) => {
    try {
      const { api } = await import("../../../lib/api");
      await api.patch(`/guilds/${activeGuildId}/members/${targetUserId}`, {
        is_muted: !currentMute,
      });
      queryClient.invalidateQueries({
        queryKey: membersKeys.list(activeGuildId || ""),
      });
    } catch (err: unknown) {
      useUIStore.getState().showToast(normalizeError(err).message, "error");
    }
  };

  const mutedMembers = members.filter((m) => m.is_muted);

  return (
    <div className="flex-1 flex flex-col gap-3.5 min-h-0">
      <div className="border-b border-border-custom pb-5">
        <h3 className="ui-heading">Members Directory</h3>
        <p className="text-xs text-text-muted mt-1.5 font-normal">
          Manage server memberships, roles, mutes, and bans.
        </p>
      </div>

      {/* Tabs */}
      <div className="flex border-b border-border-custom shrink-0 gap-1.5 overflow-x-auto whitespace-nowrap text-sm">
        <button
          onClick={() => setCurrentSubTab("all")}
          className={`px-3 py-1.5 font-semibold border-b-2 cursor-pointer transition-colors ${
            currentSubTab === "all"
              ? "border-accent-border text-text-primary"
              : "border-transparent text-text-muted hover:text-text-primary"
          }`}
        >
          All Members ({members.length})
        </button>
        <button
          onClick={() => setCurrentSubTab("muted")}
          className={`px-3 py-1.5 font-semibold border-b-2 cursor-pointer transition-colors ${
            currentSubTab === "muted"
              ? "border-accent-border text-text-primary"
              : "border-transparent text-text-muted hover:text-text-primary"
          }`}
        >
          Muted Members ({mutedMembers.length})
        </button>
        {(canBanMembers || requesterIsOwner) && (
          <button
            onClick={() => setCurrentSubTab("banned")}
            className={`px-3 py-1.5 font-semibold border-b-2 cursor-pointer transition-colors ${
              currentSubTab === "banned"
                ? "border-accent-border text-text-primary"
                : "border-transparent text-text-muted hover:text-text-primary"
            }`}
          >
            Banned Members ({bans.length})
          </button>
        )}
      </div>

      {/* Search Bar */}
      <div className="relative shrink-0">
        <input
          type="text"
          placeholder={
            currentSubTab === "banned"
              ? "Search banned users..."
              : currentSubTab === "muted"
                ? "Search muted members..."
                : "Search members..."
          }
          value={memberSearch}
          onChange={(e) => setMemberSearch(e.target.value)}
          className="ui-input pl-9 pr-3"
          aria-label="Search members"
        />
        <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 size-4 text-text-muted" />
      </div>

      {/* Content Area */}
      <div className="flex-1 overflow-y-auto divide-y divide-border-custom pr-1">
        {/* ALL MEMBERS TAB */}
        {currentSubTab === "all" &&
          members
            .filter((m) => m.username.toLowerCase().includes(memberSearch.toLowerCase()))
            .map((m) => {
              const editable = canManageTarget(m.user_id, m.roles);
              return (
                <div
                  key={m.user_id}
                  className="flex flex-col sm:flex-row sm:items-center justify-between py-2 px-1 gap-2.5 hover:bg-bg-secondary/30 transition-colors"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <div className="h-8 w-8 bg-accent rounded-full flex items-center justify-center font-bold text-accent-foreground text-xs select-none shrink-0">
                      {m.username.substring(0, 2).toUpperCase()}
                    </div>
                    <div className="min-w-0">
                      <h4 className="text-xs font-semibold text-text-primary flex items-center gap-1.5">
                        <span className="truncate">
                          {m.nickname || m.display_name || m.username}
                        </span>
                        {m.user_id === activeGuild?.owner_id && (
                          <span className="text-xs bg-warning/10 text-warning px-1 py-0.2 rounded border border-warning/20 font-normal">
                            Owner
                          </span>
                        )}
                      </h4>
                      <p className="text-xs text-text-muted">@{m.username}</p>
                    </div>
                  </div>

                  {/* Actions Grid */}
                  <div className="flex flex-wrap items-center gap-1.5 justify-end">
                    {/* Roles Badges */}
                    <div className="flex flex-wrap gap-1">
                      {roles
                        .filter((r) => !r.is_default && (m.roles || []).includes(r.id))
                        .map((r) => {
                          const hex = getRoleColorHex(r.color);
                          const canRemoveRole =
                            (canManageRoles || requesterIsOwner) &&
                            editable &&
                            (requesterIsOwner || requesterHighestRolePos > r.position);

                          return (
                            <span
                              key={r.id}
                              style={{
                                borderColor: hex + "30",
                                color: hex,
                                backgroundColor: hex + "12",
                              }}
                              className="inline-flex items-center gap-1 text-xs font-semibold border rounded px-1.5 py-0.5 select-none leading-none shrink-0"
                            >
                              <span>{r.name}</span>
                              {canRemoveRole && (
                                <button
                                  onClick={() => handleUnassignRole(m.user_id, r.id)}
                                  className="hover:bg-destructive/20 hover:text-destructive rounded-sm w-3 h-3 flex items-center justify-center text-xs cursor-pointer"
                                >
                                  ✕
                                </button>
                              )}
                            </span>
                          );
                        })}
                    </div>

                    {/* Add Role Plus */}
                    {(canManageRoles || requesterIsOwner) && editable && (
                      <div className="relative">
                        <button
                          onClick={() =>
                            setActiveMemberDropdown(
                              activeMemberDropdown === m.user_id ? null : m.user_id,
                            )
                          }
                          className="h-5 px-1.5 border border-border-custom hover:border-text-muted rounded bg-bg-tertiary text-xs font-bold text-text-secondary hover:text-text-primary cursor-pointer flex items-center gap-1"
                        >
                          <span>+ Add Role</span>
                        </button>

                        {activeMemberDropdown === m.user_id && (
                          <div className="absolute right-0 mt-1 w-36 bg-bg-secondary border border-border-custom rounded shadow-md py-1 z-40 max-h-32 overflow-y-auto">
                            {roles
                              .filter(
                                (r) =>
                                  !r.is_default &&
                                  !(m.roles || []).includes(r.id) &&
                                  (requesterIsOwner || requesterHighestRolePos > r.position),
                              )
                              .map((r) => (
                                <button
                                  key={r.id}
                                  onClick={() => handleAssignRole(m.user_id, r.id)}
                                  className="w-full text-left px-2.5 py-1 hover:bg-bg-tertiary text-xs font-semibold text-text-secondary hover:text-text-primary cursor-pointer truncate select-none"
                                >
                                  {r.name}
                                </button>
                              ))}
                            {roles.filter(
                              (r) =>
                                !r.is_default &&
                                !(m.roles || []).includes(r.id) &&
                                (requesterIsOwner || requesterHighestRolePos > r.position),
                            ).length === 0 && (
                              <span className="block px-2.5 py-1 text-xs text-text-muted italic select-none">
                                No roles to add
                              </span>
                            )}
                          </div>
                        )}
                      </div>
                    )}

                    {/* Mute, Kick, Ban inline actions */}
                    {m.user_id !== user?.id && m.user_id !== activeGuild?.owner_id && (
                      <div className="flex items-center gap-1 border-l border-border-custom/50 pl-1.5">
                        {/* Mute button */}
                        {editable && (
                          <button
                            onClick={() => handleMuteToggle(m.user_id, m.is_muted)}
                            className={`p-1 rounded cursor-pointer transition-colors ${
                              m.is_muted
                                ? "bg-destructive/10 text-destructive hover:bg-destructive/20"
                                : "text-text-muted hover:bg-bg-tertiary hover:text-text-primary"
                            }`}
                            title={m.is_muted ? "Unmute Server Audio" : "Server Mute Audio"}
                          >
                            {m.is_muted ? (
                              <VolumeX className="h-3.5 w-3.5" />
                            ) : (
                              <Volume2 className="h-3.5 w-3.5" />
                            )}
                          </button>
                        )}

                        {/* Kick button */}
                        {(canKickMembers || requesterIsOwner) && editable && (
                          <button
                            onClick={() => handleKick(m.user_id, m.username)}
                            className="p-1 text-text-muted hover:bg-destructive/10 hover:text-destructive rounded cursor-pointer transition-colors"
                            title="Kick Member"
                          >
                            <UserMinus className="h-3.5 w-3.5" />
                          </button>
                        )}

                        {/* Ban button */}
                        {(canBanMembers || requesterIsOwner) && editable && (
                          <button
                            onClick={() => handleBan(m.user_id, m.username)}
                            className="p-1 text-text-muted hover:bg-destructive/10 hover:text-destructive rounded cursor-pointer transition-colors"
                            title="Ban Member"
                          >
                            <Ban className="h-3.5 w-3.5" />
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                </div>
              );
            })}

        {/* MUTED MEMBERS TAB */}
        {currentSubTab === "muted" &&
          mutedMembers
            .filter((m) => m.username.toLowerCase().includes(memberSearch.toLowerCase()))
            .map((m) => {
              const editable = canManageTarget(m.user_id, m.roles);
              return (
                <div
                  key={m.user_id}
                  className="flex items-center justify-between py-2 px-1 hover:bg-bg-secondary/30 transition-colors"
                >
                  <div className="flex items-center gap-2">
                    <div className="h-7 w-7 bg-destructive/10 text-destructive rounded-full flex items-center justify-center font-bold text-xs select-none">
                      <VolumeX className="h-3.5 w-3.5" />
                    </div>
                    <div>
                      <h4 className="text-xs font-semibold text-text-primary">
                        {m.nickname || m.display_name || m.username}
                      </h4>
                      <p className="text-xs text-text-muted">@{m.username}</p>
                    </div>
                  </div>

                  {editable && (
                    <button
                      onClick={() => handleMuteToggle(m.user_id, m.is_muted)}
                      className="px-2.5 py-1 bg-bg-tertiary border border-border-custom hover:bg-bg-secondary rounded text-xs font-semibold text-text-secondary hover:text-text-primary cursor-pointer transition-colors"
                    >
                      Unmute Member
                    </button>
                  )}
                </div>
              );
            })}
        {currentSubTab === "muted" && mutedMembers.length === 0 && (
          <div className="text-center text-text-muted text-xs py-6">
            No muted members in this server.
          </div>
        )}

        {/* BANNED MEMBERS TAB */}
        {currentSubTab === "banned" &&
          (canBanMembers || requesterIsOwner) &&
          bans
            .filter((b) => b.username.toLowerCase().includes(memberSearch.toLowerCase()))
            .map((b) => (
              <div
                key={b.user_id}
                className="flex items-center justify-between py-2 px-1 hover:bg-bg-secondary/30 transition-colors"
              >
                <div className="flex items-center gap-2">
                  <div className="h-7 w-7 bg-destructive/10 text-destructive rounded-full flex items-center justify-center font-bold text-xs select-none">
                    <Ban className="h-3.5 w-3.5" />
                  </div>
                  <div>
                    <h4 className="text-xs font-semibold text-text-primary">
                      {b.display_name || b.username}
                    </h4>
                    <p className="text-xs text-text-muted">@{b.username}</p>
                    {b.reason && (
                      <p className="text-xs text-destructive/90 mt-0.5 italic font-medium">
                        Reason: &quot;{b.reason}&quot;
                      </p>
                    )}
                  </div>
                </div>

                <button
                  onClick={() => handleUnban(b.user_id, b.username)}
                  className="px-2.5 py-1 bg-bg-tertiary border border-border-custom hover:border-accent-border text-accent-text hover:text-accent-text rounded text-xs font-semibold cursor-pointer transition-colors flex items-center gap-1"
                >
                  <ShieldCheck className="h-3.5 w-3.5" />
                  <span>Revoke Ban</span>
                </button>
              </div>
            ))}
        {currentSubTab === "banned" && bans.length === 0 && (
          <div className="text-center text-text-muted text-xs py-6">No banned users.</div>
        )}
      </div>
      {confirmAction && (
        <ConfirmActionDialog action={confirmAction} onClose={() => setConfirmAction(null)} />
      )}
    </div>
  );
}
