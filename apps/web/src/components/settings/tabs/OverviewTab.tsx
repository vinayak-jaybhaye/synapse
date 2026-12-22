"use client";

import { useStagedImage } from "../useStagedImage";
import React from "react";
import { useGuildPermissions } from "../../../hooks/usePermissions";
import { guildsApi } from "../../../services/api/guilds";
import MediaUploadControl from "../MediaUploadControl";
import { useSettingsForm } from "../../../hooks/useSettingsForm";
import UnsavedChangesBar from "../UnsavedChangesBar";
import { Guild } from "../../../types";
import { useQueryClient } from "@tanstack/react-query";
import { GUILDS_QUERY_KEY } from "../../../services/query/useGuilds";

interface OverviewTabProps {
  activeGuild: Guild;
}

export default function OverviewTab({ activeGuild }: OverviewTabProps) {
  const queryClient = useQueryClient();

  const icon = useStagedImage(activeGuild.icon_key);
  const banner = useStagedImage(activeGuild.banner_key);
  const { canManageGuild } = useGuildPermissions(activeGuild?.permissions);

  const { data, isDirty, handleChange, reset } = useSettingsForm({
    name: activeGuild.name || "",
    description: activeGuild.description || "",
  });

  const handleDiscard = () => {
    icon.reset();
    banner.reset();
    reset();
  };

  const handleSave = async () => {
    const payload: Record<string, unknown> = {};
    if (data.name !== activeGuild.name) payload.name = data.name;
    if (data.description !== (activeGuild.description ?? ""))
      payload.description = data.description;
    if (icon.uploadId) payload.icon_upload_id = icon.uploadId;
    if (icon.removed) payload.remove_icon = true;
    if (banner.uploadId) payload.banner_upload_id = banner.uploadId;
    if (banner.removed) payload.remove_banner = true;
    const updated = await guildsApi.updateGuild(activeGuild.id, payload);
    queryClient.setQueryData<Guild[]>(GUILDS_QUERY_KEY, (guilds) =>
      guilds?.map((guild) =>
        guild.id === activeGuild.id
          ? {
              ...guild,
              ...updated,
              description: updated.description,
              banner_key: updated.banner_key,
              icon_key: updated.icon_key,
            }
          : guild,
      ),
    );
    void queryClient.invalidateQueries({ queryKey: GUILDS_QUERY_KEY });
    icon.commit();
    banner.commit();
    reset();
  };

  return (
    <div className="space-y-4 sm:space-y-5">
      <div className="border-b border-border-custom pb-4">
        <h3 className="ui-heading">Server Overview</h3>
        <p className="text-xs text-text-muted mt-1.5 font-normal">
          Manage server identity and appearance.
        </p>
      </div>

      <div className="space-y-4">
        {/* Banner Upload */}
        <div
          className="relative ui-card p-4 space-y-2"
          title={!canManageGuild ? "You need MANAGE_GUILD permission to change the banner." : ""}
        >
          <label className="block text-xs font-medium text-text-primary">
            Server Banner Background
          </label>
          <MediaUploadControl
            category="guild-banner"
            guildId={activeGuild.id}
            aspectRatio="video"
            {...banner.control}
            disabled={!canManageGuild}
          />
        </div>

        {/* Icon Upload */}
        <div
          className="relative ui-card p-4 space-y-2"
          title={!canManageGuild ? "You need MANAGE_GUILD permission to change the icon." : ""}
        >
          <label className="block text-xs font-medium text-text-primary">Server Icon</label>
          <div className="flex justify-start">
            <MediaUploadControl
              category="guild-icon"
              guildId={activeGuild.id}
              aspectRatio="square"
              {...icon.control}
              disabled={!canManageGuild}
            />
          </div>
        </div>

        {/* Name */}
        <div
          className="relative ui-card p-4 space-y-1.5"
          title={!canManageGuild ? "You need MANAGE_GUILD permission to change the name." : ""}
        >
          <label className="block text-xs font-medium text-text-primary">Server Name</label>
          <input
            type="text"
            className="ui-input"
            value={data.name}
            onChange={(e) => handleChange("name", e.target.value)}
            disabled={!canManageGuild}
            maxLength={100}
          />
        </div>

        {/* Description */}
        <div
          className="relative ui-card p-4 space-y-1.5"
          title={
            !canManageGuild ? "You need MANAGE_GUILD permission to change the description." : ""
          }
        >
          <label className="block text-xs font-medium text-text-primary">Server Description</label>
          <textarea
            className="ui-input min-h-[80px] resize-y"
            value={data.description}
            onChange={(e) => handleChange("description", e.target.value)}
            placeholder="What is this server about?"
            maxLength={500}
            disabled={!canManageGuild}
          />
        </div>
      </div>

      <UnsavedChangesBar
        show={isDirty || icon.dirty || banner.dirty}
        onSave={handleSave}
        onDiscard={handleDiscard}
      />
    </div>
  );
}
