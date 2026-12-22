"use client";

import { useState } from "react";
import { useUIStore } from "../../store/ui-store";
import { useChannels } from "../../services/query/useChannels";
import { Shield, Settings } from "lucide-react";
import ChannelPermissionsTab from "./tabs/ChannelPermissionsTab";
import ChannelOverviewTab from "./tabs/ChannelOverviewTab";
import { useGuildStore } from "../../store/guild-store";
import SettingsShell from "./SettingsShell";

const tabs = [
  { id: "overview", label: "Overview", icon: Settings },
  { id: "permissions", label: "Permissions", icon: Shield },
];

export default function ChannelSettingsModal() {
  const { showChannelSettings, setShowChannelSettings, activeChannelSettingsId } = useUIStore();
  const [activeTab, setActiveTab] = useState("overview");
  const activeGuildId = useGuildStore((s) => s.activeGuildId);
  const { channels } = useChannels(activeGuildId || undefined);
  const activeChannel = channels.find((channel) => channel.id === activeChannelSettingsId);
  if (!showChannelSettings || !activeChannel) return null;
  return (
    <SettingsShell
      title="Channel settings"
      subtitle={activeChannel.name}
      tabs={tabs}
      activeTab={activeTab}
      onTabChange={setActiveTab}
      onClose={() => setShowChannelSettings(false)}
    >
      {activeTab === "overview" && <ChannelOverviewTab activeChannel={activeChannel} />}
      {activeTab === "permissions" && <ChannelPermissionsTab channelId={activeChannel.id} />}
    </SettingsShell>
  );
}
