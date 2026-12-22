/* eslint-disable @next/next/no-img-element */
"use client";

import { useSettingsGuard } from "../SettingsGuard";
import { useStagedImage } from "../useStagedImage";
import React from "react";
import { LogOut, User, ShieldBan } from "lucide-react";
import { useAuthStore } from "../../../store/auth-store";
import { usersApi } from "../../../services/api/users";
import { useBlockedUsers, useUnblockUser } from "../../../services/query/useBlocks";
import { useUserProfile } from "../../../features/profile/api/use-profile";
import MediaUploadControl from "../MediaUploadControl";
import { useSettingsForm } from "../../../hooks/useSettingsForm";
import UnsavedChangesBar from "../UnsavedChangesBar";
import { getMediaUrl } from "../../../lib/media";
import ProfileCard from "../../ui/ProfileCard";

function BlockedUserItem({ userId }: { userId: string }) {
  const { data: profile, isLoading } = useUserProfile(userId, true);
  const { mutate: unblock, isPending } = useUnblockUser();

  if (isLoading) {
    return <div className="animate-pulse bg-bg-tertiary h-10 rounded"></div>;
  }
  if (!profile) return null;

  return (
    <div className="flex items-center justify-between p-2 rounded bg-bg-tertiary border border-border-custom">
      <div className="flex items-center gap-2">
        <div className="w-8 h-8 rounded-full bg-accent flex items-center justify-center text-xs font-bold text-accent-foreground overflow-hidden">
          {profile.avatar_key ? (
            <img
              src={getMediaUrl(profile.avatar_key)}
              alt=""
              className="w-full h-full object-cover"
            />
          ) : (
            profile.username.charAt(0).toUpperCase()
          )}
        </div>
        <div className="text-xs">
          <p className="font-bold text-text-primary">{profile.display_name || profile.username}</p>
          <p className="text-text-muted">@{profile.username}</p>
        </div>
      </div>
      <button
        onClick={() => unblock(userId)}
        disabled={isPending}
        className="px-2 py-1 text-xs font-medium bg-destructive/10 hover:bg-destructive/20 text-destructive rounded disabled:opacity-50 transition-colors"
      >
        Unblock
      </button>
    </div>
  );
}

export default function ProfileTab() {
  const { user, setUser, logout } = useAuthStore();
  const { data: fullProfile } = useUserProfile(user?.id || "", !!user?.id);

  const { request } = useSettingsGuard();
  const avatar = useStagedImage(user?.avatar_key);
  const banner = useStagedImage(user?.banner_key);
  const { data: blockedUsers } = useBlockedUsers();

  const { data, isDirty, handleChange, reset } = useSettingsForm({
    displayName: user?.display_name || "",
    bio: user?.bio || "",
  });

  const handleDiscard = () => {
    avatar.reset();
    banner.reset();
    reset();
  };

  const handleSave = async () => {
    const payload: Record<string, unknown> = {};
    if (data.displayName !== (user?.display_name ?? "")) payload.display_name = data.displayName;
    if (data.bio !== (user?.bio ?? "")) payload.bio = data.bio;
    if (avatar.uploadId) payload.avatar_upload_id = avatar.uploadId;
    if (avatar.removed) payload.remove_avatar = true;
    if (banner.uploadId) payload.banner_upload_id = banner.uploadId;
    if (banner.removed) payload.remove_banner = true;
    const updated = await usersApi.updateProfile(payload);
    setUser(updated);
    avatar.commit();
    banner.commit();
    reset();
  };

  const joinedDate = fullProfile?.created_at
    ? new Date(fullProfile.created_at).toLocaleDateString(undefined, {
        year: "numeric",
        month: "short",
        day: "numeric",
      })
    : undefined;

  return (
    <div className="space-y-4 sm:space-y-5">
      {/* Header */}
      <div className="border-b border-border-custom pb-4">
        <div className="flex items-center gap-1.5">
          <User className="h-4 w-4 text-text-secondary" />
          <h3 className="ui-heading">Profile</h3>
        </div>
        <p className="text-xs text-text-muted mt-1.5">
          Customize your display identity, bio, and profile graphics.
        </p>
      </div>

      {/* Main Grid Layout */}
      <div className="grid grid-cols-1 @[44rem]/settings:grid-cols-5 gap-4 @[44rem]/settings:gap-6 items-start">
        {/* Left Form (Col span 3) */}
        <div className="@[44rem]/settings:col-span-3 space-y-4">
          {/* Banner Upload Card */}
          <div className="ui-card p-4 space-y-2">
            <label className="block text-xs font-medium text-text-primary">Profile Banner</label>
            <MediaUploadControl category="banner" aspectRatio="video" {...banner.control} />
          </div>

          {/* Avatar Upload Card */}
          <div className="ui-card p-4 flex flex-col sm:flex-row items-center gap-3">
            <MediaUploadControl category="avatar" aspectRatio="square" {...avatar.control} />
            <div className="text-center sm:text-left space-y-0.5">
              <label className="block text-xs font-medium text-text-primary">Avatar Image</label>
              <p className="text-xs text-text-muted">
                JPG, PNG, GIF or WebP. Recommend square dimensions.
              </p>
            </div>
          </div>

          {/* Form Fields Card */}
          <div className="ui-card p-4 space-y-3">
            {/* Display Name */}
            <div className="space-y-1">
              <label className="block text-xs font-medium text-text-primary">Display Name</label>
              <input
                type="text"
                className="ui-input"
                value={data.displayName}
                onChange={(e) => handleChange("displayName", e.target.value)}
                placeholder={user?.username}
              />
            </div>

            {/* Username */}
            <div className="space-y-1 opacity-80">
              <label className="block text-xs font-medium text-text-primary">Username</label>
              <input
                type="text"
                className="ui-input select-all"
                value={user?.username || ""}
                disabled
              />
            </div>

            {/* Bio */}
            <div className="space-y-1">
              <label className="block text-xs font-medium text-text-primary">About Me</label>
              <textarea
                className="ui-input min-h-[80px] resize-y"
                value={data.bio}
                onChange={(e) => handleChange("bio", e.target.value)}
                placeholder="Tell everyone a little bit about yourself..."
                maxLength={190}
              />
            </div>
          </div>

          {/* Account Actions */}
          <div className="ui-card p-4 space-y-2">
            <label className="block text-xs font-medium text-text-primary">Account Actions</label>
            <div>
              <button
                onClick={() => request(logout)}
                type="button"
                className="px-3 py-1.5 bg-destructive/10 hover:bg-destructive/20 border border-destructive/20 text-destructive rounded text-xs font-medium transition-colors cursor-pointer flex items-center gap-1.5"
              >
                <LogOut className="h-3.5 w-3.5" />
                Log Out
              </button>
            </div>
          </div>

          {/* Blocked Users */}
          <div className="ui-card p-4 space-y-2">
            <label className="flex items-center gap-1.5 text-xs font-medium text-text-primary">
              <ShieldBan className="h-3.5 w-3.5" />
              Blocked Users
            </label>
            <div className="space-y-2 max-h-48 overflow-y-auto no-scrollbar pr-1">
              {blockedUsers && blockedUsers.length > 0 ? (
                blockedUsers.map((id) => <BlockedUserItem key={id} userId={id} />)
              ) : (
                <p className="text-xs text-text-muted py-2">You haven&apos;t blocked anyone.</p>
              )}
            </div>
          </div>
        </div>

        {/* Right Preview Card (Col span 2) */}
        <div className="@[44rem]/settings:col-span-2 flex flex-col items-center gap-2 @[44rem]/settings:sticky @[44rem]/settings:top-4">
          <span className="text-xs text-text-muted font-semibold select-none">Live Preview</span>

          <ProfileCard
            id={user?.id || "account"}
            name={data.displayName || user?.username || "Your account"}
            username={user?.username || "username"}
            avatarUrl={avatar.control.currentUrl}
            bannerUrl={banner.control.currentUrl}
            bio={data.bio}
            joinedDate={joinedDate}
          />
        </div>
      </div>

      <UnsavedChangesBar
        show={isDirty || avatar.dirty || banner.dirty}
        onSave={handleSave}
        onDiscard={handleDiscard}
      />
    </div>
  );
}
