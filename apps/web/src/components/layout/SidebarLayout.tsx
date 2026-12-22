"use client";

import { useEffect, useRef, useSyncExternalStore } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { PanelLeft, PanelLeftClose, Users } from "lucide-react";
import { useUIStore } from "../../store/ui-store";
import GuildList from "../guilds/GuildList";
import ChannelSidebar from "../channels/ChannelSidebar";
import ChatArea from "../chat/ChatArea";
import MembersSidebar from "../members/MembersSidebar";
import VoiceFloatingOverlay from "../voice/VoiceFloatingOverlay";
import VoiceAudio from "../voice/VoiceAudio";
import { useChannelStore } from "../../store/channel-store";
import { useGuildStore } from "../../store/guild-store";
import { useChannels } from "../../services/query/useChannels";
import { IconButton } from "../ui/Button";
import PanelDivider from "./PanelDivider";
import { railWidth, workspaceLayout } from "./workspaceLayout";

function subscribeWidth(notify: () => void) {
  window.addEventListener("resize", notify);
  return () => window.removeEventListener("resize", notify);
}

function CommunityRail({ showAccount = false }: { showAccount?: boolean }) {
  return (
    <div
      style={{ width: railWidth }}
      className="flex shrink-0 flex-col items-center border-r border-border-custom bg-bg-tertiary py-4"
    >
      <GuildList showAccount={showAccount} />
    </div>
  );
}

export default function SidebarLayout() {
  const ui = useUIStore();
  const width = useSyncExternalStore(
    subscribeWidth,
    () => window.innerWidth,
    () => 0,
  );
  const layout = workspaceLayout(width, ui);
  const viewedChannelId = useChannelStore((s) => s.activeChannelId);
  const guildId = useGuildStore((s) => s.activeGuildId);
  const { channels } = useChannels(guildId || undefined);
  const allowMembers =
    !!guildId && !channels.some((channel) => channel.id === viewedChannelId && channel.type === 1);

  const showNavigation = layout.navigationDrawer && ui.mobileChannelsOpen;
  const showMembers = allowMembers && layout.membersDrawer && ui.mobileMembersOpen;

  // Do not reopen an old drawer when shrinking again after a resize.
  const { mobileChannelsOpen, mobileMembersOpen, setMobileChannelsOpen, setMobileMembersOpen } = ui;
  useEffect(() => {
    if (mobileChannelsOpen && !showNavigation) setMobileChannelsOpen(false);
    if (mobileMembersOpen && !showMembers) setMobileMembersOpen(false);
  }, [
    mobileChannelsOpen,
    mobileMembersOpen,
    showNavigation,
    showMembers,
    setMobileChannelsOpen,
    setMobileMembersOpen,
  ]);

  const opener = useRef<HTMLButtonElement | null>(null);
  const conversation = useRef<HTMLDivElement>(null);

  const restoreToggleFocus = useRef(false);

  function toggleNavigation(event: React.MouseEvent<HTMLButtonElement>) {
    opener.current = event.currentTarget;
    if (layout.navigationDrawer) setMobileChannelsOpen(!showNavigation);
    else {
      // The desktop toggle moves between the sidebar and the conversation header.
      restoreToggleFocus.current = event.detail === 0;
      ui.setChannelSidebarCollapsed(!ui.channelSidebarCollapsed);
    }
  }

  const navigationButton = (
    <IconButton
      ref={(button) => {
        if (button && restoreToggleFocus.current) {
          restoreToggleFocus.current = false;
          button.focus({ preventScroll: true });
        }
      }}
      label={layout.channelsWidth ? "Collapse conversations" : "Open conversations"}
      aria-expanded={!!layout.channelsWidth || showNavigation}
      onClick={toggleNavigation}
    >
      {layout.channelsWidth ? (
        <PanelLeftClose className="size-5" />
      ) : (
        <PanelLeft className="size-5" />
      )}
    </IconButton>
  );
  const membersButton = allowMembers && (
    <IconButton
      label="Toggle members list"
      aria-expanded={!!layout.membersWidth || showMembers}
      onClick={(event) => {
        opener.current = event.currentTarget;
        if (layout.membersDrawer) setMobileMembersOpen(!showMembers);
        else ui.setMembersSidebarCollapsed(!ui.membersSidebarCollapsed);
      }}
    >
      <Users className="size-5" />
    </IconButton>
  );

  return (
    <div className="flex h-dvh w-full overflow-hidden bg-bg-primary text-text-primary font-sans">
      <a href="#conversation" className="workspace-skip">
        Skip to conversation
      </a>
      {!layout.navigationDrawer && <CommunityRail showAccount={!layout.channelsWidth} />}
      {layout.channelsWidth > 0 && (
        <div
          style={{ width: layout.channelsWidth }}
          className="relative flex h-full shrink-0 flex-col border-r border-border-custom bg-bg-secondary"
        >
          <ChannelSidebar collapseButton={navigationButton} />
          <PanelDivider
            panel="channels"
            width={layout.channelsWidth}
            max={layout.channelsMax}
            savedWidth={ui.channelSidebarWidth}
            onCollapse={() => ui.setChannelSidebarCollapsed(true)}
            onResize={ui.setChannelSidebarWidth}
          />
        </div>
      )}
      <div className="relative flex h-full min-w-0 flex-1 flex-col bg-bg-primary">
        <div
          id="conversation"
          ref={conversation}
          tabIndex={-1}
          className="relative min-h-0 min-w-0 flex-1"
        >
          <ChatArea
            navigationButton={layout.channelsWidth ? null : navigationButton}
            membersButton={membersButton}
            browseChannels={layout.channelsWidth ? undefined : toggleNavigation}
          />
        </div>
        {!layout.channelsWidth && !showNavigation && <VoiceFloatingOverlay />}
      </div>
      {allowMembers && layout.membersWidth > 0 && (
        <div
          style={{ width: layout.membersWidth }}
          className="relative flex h-full shrink-0 flex-col border-l border-border-custom bg-bg-secondary"
        >
          <PanelDivider
            panel="members"
            width={layout.membersWidth}
            max={layout.membersMax}
            savedWidth={ui.membersSidebarWidth}
            onCollapse={() => ui.setMembersSidebarCollapsed(true)}
            onResize={ui.setMembersSidebarWidth}
          />
          <MembersSidebar />
        </div>
      )}
      <Dialog.Root
        open={showNavigation || showMembers}
        onOpenChange={(open) => {
          if (!open) {
            setMobileChannelsOpen(false);
            setMobileMembersOpen(false);
          }
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-black/55" />
          <Dialog.Content
            aria-describedby={undefined}
            onOpenAutoFocus={(event) => {
              event.preventDefault();
              (event.target as HTMLElement).focus();
            }}
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              const target = opener.current;
              if (target?.isConnected) target.focus({ preventScroll: true });
              else conversation.current?.focus({ preventScroll: true });
            }}
            className={`fixed inset-y-0 z-[41] flex w-full bg-bg-secondary shadow-xl ${showNavigation ? "left-0 max-w-[440px]" : "right-0 max-w-[340px]"}`}
          >
            <Dialog.Title className="sr-only">
              {showNavigation ? "Conversations" : "Members"}
            </Dialog.Title>
            {showNavigation ? (
              <>
                <CommunityRail />
                <div className="min-w-0 flex-1">
                  <ChannelSidebar onChannelClick={() => setMobileChannelsOpen(false)} />
                </div>
              </>
            ) : (
              <MembersSidebar onClose={() => setMobileMembersOpen(false)} />
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      <VoiceAudio />
    </div>
  );
}
