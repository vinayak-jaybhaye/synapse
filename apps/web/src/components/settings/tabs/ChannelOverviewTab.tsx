"use client";

import { useQueryClient } from "@tanstack/react-query";
import { channelsKeys } from "../../../services/query/useChannels";
import { useGuildPermissions } from "../../../hooks/usePermissions";
import { useGuildStore } from "../../../store/guild-store";
import { useGuilds } from "../../../services/query/useGuilds";
import { channelsApi } from "../../../services/api/channels";
import { useSettingsForm } from "../../../hooks/useSettingsForm";

import UnsavedChangesBar from "../UnsavedChangesBar";
import { Channel } from "../../../types";

interface ChannelOverviewTabProps {
  activeChannel: Channel;
}

export default function ChannelOverviewTab({ activeChannel }: ChannelOverviewTabProps) {
  const queryClient = useQueryClient();
  const { activeGuildId } = useGuildStore();
  const { guilds } = useGuilds();

  const activeGuild = guilds.find((g) => g.id === activeGuildId);
  const { canManageChannels } = useGuildPermissions(activeGuild?.permissions);

  const { data, isDirty, handleChange, reset } = useSettingsForm({
    name: activeChannel.name || "",
    topic: activeChannel.topic || "",
  });

  const handleSave = async () => {
    const updated = await channelsApi.updateChannel(activeChannel.id, {
      name: data.name !== activeChannel.name ? data.name : undefined,
      topic: data.topic !== (activeChannel.topic ?? "") ? data.topic : undefined,
    });
    if (activeGuildId) {
      const queryKey = channelsKeys.list(activeGuildId);
      queryClient.setQueryData<Channel[]>(queryKey, (channels) =>
        channels?.map((channel) =>
          channel.id === activeChannel.id
            ? { ...channel, ...updated, topic: updated.topic }
            : channel,
        ),
      );
      void queryClient.invalidateQueries({ queryKey });
    }
    reset();
  };

  return (
    <div className="space-y-5 pb-20 overflow-y-auto h-full pr-1">
      <div className="border-b border-border-custom pb-5">
        <h3 className="ui-heading">Overview</h3>
        <p className="text-xs text-text-muted mt-1.5 font-normal">
          Manage general configurations and topic settings.
        </p>
      </div>

      <div className="space-y-4">
        {/* Name */}
        <div
          className="relative ui-card p-4 space-y-1.5"
          title={
            !canManageChannels ? "You need MANAGE_CHANNELS permission to change the name." : ""
          }
        >
          <label className="block text-xs font-medium text-text-primary">Channel Name</label>
          <div className="relative">
            <span className="absolute left-2.5 top-1.5 text-xs text-text-muted select-none">#</span>
            <input
              type="text"
              className="ui-input pl-6 pr-2.5"
              value={data.name}
              onChange={(e) =>
                handleChange("name", e.target.value.toLowerCase().replace(/\s+/g, "-"))
              }
              disabled={!canManageChannels}
              maxLength={100}
            />
          </div>
        </div>

        {/* Topic */}
        <div
          className="relative bg-bg-secondary  rounded p-3 space-y-1.5"
          title={
            !canManageChannels ? "You need MANAGE_CHANNELS permission to change the topic." : ""
          }
        >
          <label className="block text-xs font-medium text-text-primary">Channel Topic</label>
          <textarea
            className="ui-input min-h-[80px] resize-y"
            value={data.topic}
            onChange={(e) => handleChange("topic", e.target.value)}
            placeholder="Let everyone know how to use this channel!"
            maxLength={1024}
            disabled={!canManageChannels}
          />
        </div>
      </div>

      <UnsavedChangesBar show={isDirty} onSave={handleSave} onDiscard={reset} />
    </div>
  );
}
