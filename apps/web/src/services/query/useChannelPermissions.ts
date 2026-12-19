import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { channelsApi } from "../api/channels";

export const channelPermissionsKeys = {
  all: ["channelPermissions"] as const,
  list: (channelId: string) => [...channelPermissionsKeys.all, channelId] as const,
};

export function useChannelPermissions(channelId: string | undefined) {
  const queryClient = useQueryClient();
  const queryKey = channelPermissionsKeys.list(channelId || "");

  const query = useQuery({
    queryKey,
    queryFn: () => channelsApi.getChannelRolePermissions(channelId!),
    enabled: !!channelId,
    staleTime: 0,
    refetchInterval: 30_000,
  });

  const updatePermission = useMutation({
    mutationFn: (data: { roleId: string; allow: string; deny: string }) =>
      channelsApi.updateChannelRolePermission(channelId!, data.roleId, data.allow, data.deny),
    onSuccess: () => queryClient.invalidateQueries({ queryKey }),
  });

  const deletePermission = useMutation({
    mutationFn: (roleId: string) => channelsApi.deleteChannelRolePermission(channelId!, roleId),
    onSuccess: () => queryClient.invalidateQueries({ queryKey }),
  });

  return {
    permissions: query.data || [],
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    isUpdating: updatePermission.isPending || deletePermission.isPending,
    error: query.error,
    updatePermission: updatePermission.mutateAsync,
    deletePermission: deletePermission.mutateAsync,
  };
}
