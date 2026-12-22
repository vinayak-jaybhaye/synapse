"use client";

import { useUIStore } from "../../store/ui-store";
import { useGuildStore } from "../../store/guild-store";
import { useGuilds } from "../../services/query/useGuilds";
import { useGuildPermissions } from "../../hooks/usePermissions";
import { Shield, Users, Settings, FileText, Link2 } from "lucide-react";
import RolesTab from "./tabs/RolesTab";
import MembersTab from "./tabs/MembersTab";
import OverviewTab from "./tabs/OverviewTab";
import AuditLogTab from "./tabs/AuditLogTab";
import InvitesTab from "./tabs/InvitesTab";
import SettingsShell from "./SettingsShell";

export default function GuildSettingsModal() {
  const { showGuildSettings, setShowGuildSettings, guildSettingsTab, setGuildSettingsTab } =
    useUIStore();
  const activeGuildId = useGuildStore((s) => s.activeGuildId);
  const { guilds } = useGuilds();
  const activeGuild = guilds.find((guild) => guild.id === activeGuildId);
  const permissions = useGuildPermissions(activeGuild?.permissions);
  if (!showGuildSettings || !activeGuild) return null;

  const tabs = [
    { id: "overview", label: "Overview", icon: Settings, allowed: permissions.canManageGuild },
    { id: "roles", label: "Roles", icon: Shield, allowed: permissions.canManageRoles },
    {
      id: "members",
      label: "Members",
      icon: Users,
      allowed:
        permissions.canKickMembers || permissions.canBanMembers || permissions.canManageRoles,
    },
    {
      id: "invites",
      label: "Invites",
      icon: Link2,
      allowed: permissions.canManageGuild || permissions.canCreateInstantInvite,
    },
    { id: "audit_logs", label: "Audit log", icon: FileText, allowed: permissions.canViewAuditLog },
  ].filter((tab) => tab.allowed);
  const active = tabs.some((tab) => tab.id === guildSettingsTab)
    ? guildSettingsTab
    : tabs[0]?.id || "";
  return (
    <SettingsShell
      title="Server settings"
      subtitle={activeGuild.name}
      tabs={tabs}
      activeTab={active}
      onTabChange={setGuildSettingsTab}
      onClose={() => setShowGuildSettings(false)}
    >
      {active === "overview" && <OverviewTab activeGuild={activeGuild} />}
      {active === "roles" && <RolesTab />}
      {active === "members" && <MembersTab />}
      {active === "invites" && <InvitesTab />}
      {active === "audit_logs" && <AuditLogTab />}
      {!active && (
        <p className="text-sm text-text-muted">You do not have permission to manage this server.</p>
      )}
    </SettingsShell>
  );
}
