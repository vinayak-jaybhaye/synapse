"use client";

import Image from "next/image";
import { Loader2 } from "lucide-react";
import { useAuthStore } from "../store/auth-store";
import { useGuildStore } from "../store/guild-store";
import { useUIStore } from "../store/ui-store";
import { useGuilds } from "../services/query/useGuilds";
import { useChannels } from "../services/query/useChannels";
import SidebarLayout from "../components/layout/SidebarLayout";
import UserSettingsModal from "../components/settings/UserSettingsModal";
import GuildSettingsModal from "../components/settings/GuildSettingsModal";
import ChannelSettingsModal from "../components/settings/ChannelSettingsModal";
import LandingPage from "../components/landing/LandingPage";
import CreateGuildModal from "../components/modals/CreateGuildModal";
import JoinGuildModal from "../components/modals/JoinGuildModal";
import CreateChannelModal from "../components/modals/CreateChannelModal";
import CreateDMModal from "../components/modals/CreateDMModal";
import InviteModal from "../components/modals/InviteModal";

/* -------------------------------------------------------------------------- */
/*  Splash Screen                                                              */
/* -------------------------------------------------------------------------- */

function SplashScreen() {
  return (
    <div className="flex min-h-dvh w-full flex-col items-center justify-center gap-4 bg-bg-primary">
      <div className="flex size-14 items-center justify-center rounded-xl">
        <Image
          src="/synapse-logo.svg"
          alt="Synapse Logo"
          width={56}
          height={56}
          className="w-full h-full object-contain"
        />
      </div>
      <div role="status" className="flex items-center gap-2 text-sm text-text-muted">
        <Loader2 className="size-4 text-accent-text animate-spin" /> Loading workspace…
      </div>
    </div>
  );
}

/* -------------------------------------------------------------------------- */
/*  Home Page                                                                  */
/* -------------------------------------------------------------------------- */

export default function Home() {
  const { isAuthenticated, isLoading: authLoading } = useAuthStore();
  const { activeGuildId } = useGuildStore();

  const {
    showCreateGuild,
    setShowCreateGuild,
    showJoinGuild,
    setShowJoinGuild,
    showCreateChannel,
    setShowCreateChannel,
    showCreateDM,
    setShowCreateDM,
    showSettings,
    showGuildSettings,
    showChannelSettings,
  } = useUIStore();

  const { createGuild, joinGuild } = useGuilds();
  const { createChannel } = useChannels(activeGuildId || undefined);

  // Loading → branded splash
  if (authLoading) {
    return <SplashScreen />;
  }

  // Unauthenticated → Landing Page
  if (!isAuthenticated) {
    return <LandingPage />;
  }

  // Authenticated → App Shell
  return (
    <>
      <SidebarLayout />

      <CreateGuildModal
        open={showCreateGuild}
        onClose={() => setShowCreateGuild(false)}
        onCreate={createGuild}
      />

      <JoinGuildModal
        open={showJoinGuild}
        onClose={() => setShowJoinGuild(false)}
        onJoin={joinGuild}
      />

      <CreateChannelModal
        open={showCreateChannel}
        onClose={() => setShowCreateChannel(false)}
        onCreate={createChannel}
      />

      <CreateDMModal open={showCreateDM} onClose={() => setShowCreateDM(false)} />

      <InviteModal />

      {showSettings && <UserSettingsModal />}
      {showGuildSettings && <GuildSettingsModal />}
      {showChannelSettings && <ChannelSettingsModal />}
    </>
  );
}
