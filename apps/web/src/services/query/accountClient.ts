import { MutationCache, QueryClient } from "@tanstack/react-query";
import axios from "axios";
import { normalizeError } from "../../lib/api";
import { useAuthStore } from "../../store/auth-store";
import { useUIStore } from "../../store/ui-store";

export function createAccountQueryClient(sessionVersion: number): QueryClient {
  return new QueryClient({
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => {
        if (mutation.meta?.inlineError) return;
        if (axios.isCancel(error) || useAuthStore.getState().sessionVersion !== sessionVersion)
          return;
        useUIStore.getState().showToast(normalizeError(error).message, "error");
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 30 * 1000,
        refetchOnWindowFocus: false,
        retry: (failureCount, error) => failureCount < 1 && normalizeError(error).status !== 429,
      },
    },
  });
}

// Cancel and remove the old cache at the account boundary. The provider also
// replaces the client instance, so deferred mutation callbacks cannot write
// into the next account's cache.
export function bindAccountQueryClient(
  queryClient: QueryClient,
  sessionVersion: number,
): () => void {
  const clearIfChanged = () => {
    if (useAuthStore.getState().sessionVersion !== sessionVersion) {
      void queryClient.cancelQueries();
      queryClient.clear();
    }
  };
  clearIfChanged();
  const unsubscribe = useAuthStore.subscribe(clearIfChanged);
  return () => {
    unsubscribe();
    clearIfChanged();
  };
}
