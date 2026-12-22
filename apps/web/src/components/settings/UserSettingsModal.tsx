"use client";

import { useUIStore } from "../../store/ui-store";
import { User, Palette, Accessibility, Shield } from "lucide-react";
import ProfileTab from "./tabs/ProfileTab";
import AppearanceTab from "./tabs/AppearanceTab";
import AccessibilityTab from "./tabs/AccessibilityTab";
import DevicesSessionsTab from "./tabs/DevicesSessionsTab";
import SettingsShell from "./SettingsShell";

const tabs = [
  { id: "profile", label: "Profile", icon: User },
  { id: "appearance", label: "Appearance", icon: Palette },
  { id: "accessibility", label: "Accessibility", icon: Accessibility },
  { id: "devices", label: "Devices & sessions", icon: Shield },
];

export default function UserSettingsModal() {
  const { showSettings, setShowSettings, settingsTab, setSettingsTab } = useUIStore();
  if (!showSettings) return null;
  return (
    <SettingsShell
      title="Account settings"
      tabs={tabs}
      activeTab={settingsTab}
      onTabChange={setSettingsTab}
      onClose={() => setShowSettings(false)}
    >
      {settingsTab === "profile" && <ProfileTab />}
      {settingsTab === "appearance" && <AppearanceTab />}
      {settingsTab === "accessibility" && <AccessibilityTab />}
      {settingsTab === "devices" && <DevicesSessionsTab />}
    </SettingsShell>
  );
}
