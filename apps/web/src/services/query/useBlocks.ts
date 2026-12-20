import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { blocksApi } from "../api/blocks";
import { useBlockStore } from "@/store/block-store";
import { useAuthStore } from "@/store/auth-store";
import { getAccountSignal } from "@/lib/api";

export const useBlockedUsers = () => {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated);
  return useQuery({
    queryKey: ["blocked_users"],
    queryFn: async () => {
      const signal = getAccountSignal();
      const ids = await blocksApi.getBlockedUsers();
      if (!signal.aborted) useBlockStore.getState().setBlockedUserIds(ids);
      return ids;
    },
    enabled: isAuthenticated,
    staleTime: Infinity, // Rely on real-time events to update the store
  });
};

export const useBlockUser = () => {
  const queryClient = useQueryClient();
  const sessionVersion = useAuthStore((s) => s.sessionVersion);
  return useMutation({
    mutationFn: (userId: string) => blocksApi.blockUser(userId),
    onSuccess: (_, userId) => {
      if (useAuthStore.getState().sessionVersion !== sessionVersion) return;
      useBlockStore.getState().addBlockedUser(userId);
      queryClient.invalidateQueries({ queryKey: ["blocked_users"] });
    },
  });
};

export const useUnblockUser = () => {
  const queryClient = useQueryClient();
  const sessionVersion = useAuthStore((s) => s.sessionVersion);
  return useMutation({
    mutationFn: (userId: string) => blocksApi.unblockUser(userId),
    onSuccess: (_, userId) => {
      if (useAuthStore.getState().sessionVersion !== sessionVersion) return;
      useBlockStore.getState().removeBlockedUser(userId);
      queryClient.invalidateQueries({ queryKey: ["blocked_users"] });
    },
  });
};
