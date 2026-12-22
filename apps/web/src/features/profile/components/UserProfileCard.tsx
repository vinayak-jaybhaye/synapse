"use client";
import { logError } from "@/lib/logging";
import React from "react";
import { UserProfile } from "../../../types";
import { getMediaUrl } from "../../../lib/media";
import ProfileCard from "../../../components/ui/ProfileCard";
import { Button } from "../../../components/ui/Button";
import { MessageSquare, ShieldBan, ShieldCheck } from "lucide-react";
import { useDMs } from "../../../services/query/useDMs";
import { useChannelStore } from "../../../store/channel-store";
import { useGuildStore } from "../../../store/guild-store";
import { useAuthStore } from "../../../store/auth-store";
import { useBlockStore } from "../../../store/block-store";
import { useBlockUser, useUnblockUser } from "../../../services/query/useBlocks";

interface UserProfileCardProps {
  profile: UserProfile | null;
  isLoading?: boolean;
  onClose?: () => void;
}

export default function UserProfileCard({ profile, isLoading, onClose }: UserProfileCardProps) {
  const { dms } = useDMs();
  const { selectChannel } = useChannelStore();
  const { selectGuild } = useGuildStore();
  const { user: currentUser } = useAuthStore();

  const isBlocked = useBlockStore((s) => s.isBlocked(profile?.id || ""));
  const { mutate: blockUser, isPending: isBlocking } = useBlockUser();
  const { mutate: unblockUser, isPending: isUnblocking } = useUnblockUser();

  const isMe = currentUser?.id === profile?.id;

  const handleMessage = async () => {
    if (!profile) return;
    try {
      const existingDM = dms?.find((d) => d.recipient.id === profile.id);
      selectGuild(null);
      if (existingDM) {
        selectChannel(existingDM.channel_id);
      } else {
        selectChannel(`pending-dm-${profile.id}`);
      }
      if (onClose) onClose();
    } catch (err) {
      logError("Failed to start DM:", err);
    }
  };
  if (isLoading) {
    return (
      <div className="w-[300px] max-w-[calc(100vw-32px)] bg-bg-elevated border border-border-custom rounded-xl overflow-hidden shadow-xl flex flex-col animate-pulse">
        <div className="h-24 bg-bg-tertiary" />
        <div className="px-4 pb-4">
          <div className="relative -mt-10 mb-3">
            <div className="w-20 h-20 rounded-full bg-border-custom border-4 border-bg-elevated" />
          </div>
          <div className="space-y-3">
            <div className="h-5 bg-border-custom rounded w-1/2" />
            <div className="h-4 bg-border-custom rounded w-1/3" />
            <div className="h-px bg-border-custom w-full my-3" />
            <div className="h-4 bg-border-custom rounded w-full" />
            <div className="h-4 bg-border-custom rounded w-4/5" />
          </div>
        </div>
      </div>
    );
  }

  if (!profile) return null;

  const joinedDate = new Date(profile.created_at).toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });

  return (
    <div className="w-[320px] max-w-[calc(100vw-32px)]">
      <ProfileCard
        id={profile.id}
        name={profile.display_name || profile.username}
        username={profile.username}
        avatarUrl={profile.avatar_key ? getMediaUrl(profile.avatar_key) : undefined}
        bannerUrl={profile.banner_key ? getMediaUrl(profile.banner_key) : undefined}
        bio={profile.bio}
        joinedDate={joinedDate}
      >
        {profile.mutual_guilds !== undefined && profile.mutual_guilds > 0 && (
          <p className="text-xs text-text-muted">
            {profile.mutual_guilds} mutual server{profile.mutual_guilds !== 1 ? "s" : ""}
          </p>
        )}
        {!isMe && (
          <div className="flex gap-2">
            <Button variant="primary" onClick={handleMessage} className="flex-1">
              <MessageSquare className="size-4" /> Message
            </Button>
            <Button
              variant="secondary"
              onClick={() => (isBlocked ? unblockUser(profile.id) : blockUser(profile.id))}
              disabled={isBlocking || isUnblocking}
              className={isBlocked ? "text-text-secondary" : "text-destructive"}
            >
              {isBlocked ? <ShieldCheck className="size-4" /> : <ShieldBan className="size-4" />}
              {isBlocked ? "Unblock" : "Block"}
            </Button>
          </div>
        )}
      </ProfileCard>
    </div>
  );
}
