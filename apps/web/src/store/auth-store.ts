import { create } from "zustand";
import { authApi } from "../services/api/auth";
import {
  closeAccountRequests,
  getAccountSignal,
  normalizeError,
  openAccountRequests,
  setInvalidSessionHandler,
} from "../lib/api";
import { User } from "../types";
import { gateway } from "../features/realtime/gateway";
import { useVoiceStore } from "../features/voice/voiceStore";
import { useGuildStore } from "./guild-store";
import { useChannelStore } from "./channel-store";
import { usePresenceStore } from "./presence-store";
import { useTypingStore } from "./typing-store";
import { useBlockStore } from "./block-store";
import { useMessageRegistry } from "./message-registry";
import { useUIStore } from "./ui-store";

interface AuthState {
  user: User | null;
  token: string | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  isLoggingOut: boolean;
  sessionVersion: number;
  error: string | null;

  login: (email: string, password: string) => Promise<void>;
  register: (username: string, email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  expireSession: () => void;
  syncBrowserSession: () => void;
  fetchMe: () => Promise<void>;
  setUser: (user: User) => void;
  initAuth: () => Promise<void>;
  clearError: () => void;
}

function getOrCreateDeviceID(): string {
  if (typeof window === "undefined") return "web-ssr";
  let deviceId = localStorage.getItem("synapse_device_id");
  if (!deviceId) {
    deviceId =
      Math.random().toString(36).substring(2, 15) + Math.random().toString(36).substring(2, 15);
    localStorage.setItem("synapse_device_id", deviceId);
  }
  return deviceId;
}

function clearStoredSession(token: string | null): void {
  // Another tab may already have established a different account.
  if (localStorage.getItem("synapse_token") !== token) return;
  localStorage.removeItem("synapse_logged_in");
  localStorage.removeItem("synapse_token");
}

function resetAccountState(): Promise<void> {
  gateway.disconnect();
  const room = useVoiceStore.getState().room;
  // Clear the active room before disconnecting, so application listeners ignore
  // teardown events while LiveKit can still run its internal cleanup listeners.
  useVoiceStore.getState().clearActive();
  const disconnected = room?.disconnect().catch(() => {}) ?? Promise.resolve();

  useGuildStore.setState({ activeGuildId: null, guildHydration: {} });
  useChannelStore.getState().selectChannel(null);
  usePresenceStore.getState().clear();
  useTypingStore.setState({ typing: {} });
  useBlockStore.getState().setBlockedUserIds([]);
  useMessageRegistry.setState({ elements: new Map(), highlightedMessageId: null });
  useUIStore.setState({
    drafts: {},
    showCreateGuild: false,
    showJoinGuild: false,
    showInviteModal: false,
    showCreateChannel: false,
    showCreateDM: false,
    showSettings: false,
    showInbox: false,
    settingsTab: "profile",
    showGuildSettings: false,
    guildSettingsTab: "roles",
    showChannelSettings: false,
    activeChannelSettingsId: null,
    mobileChannelsOpen: false,
    mobileMembersOpen: false,
    toast: null,
  });
  return disconnected;
}

async function waitForVoiceDisconnect(disconnected: Promise<void>): Promise<void> {
  let timeout: ReturnType<typeof setTimeout> | undefined;
  try {
    await Promise.race([
      disconnected,
      new Promise<void>((resolve) => {
        timeout = setTimeout(resolve, 2_000);
      }),
    ]);
  } finally {
    if (timeout !== undefined) clearTimeout(timeout);
  }
}

// A fresh document isolates the next account from any remaining asynchronous
// work in the old React tree, including uploads and local component callbacks.
function returnToLanding(message?: string): void {
  if (typeof window === "undefined") return;
  if (message) {
    sessionStorage.setItem("synapse_logout_notice", message);
    useUIStore.getState().showToast(message, "error");
  }
  window.location.replace("/");
}

let logoutPromise: Promise<void> | null = null;
let initialized = false;

// Authentication responses set or expire a cookie shared by every tab. On
// supported origins, serialize these requests so an older response cannot
// overwrite or expire the cookie created by a newer login.
async function withAuthTransition<T>(work: () => Promise<T>): Promise<T> {
  if (typeof navigator !== "undefined" && navigator.locks) {
    return await navigator.locks.request("synapse-auth-transition", work);
  }
  return work();
}

export const useAuthStore = create<AuthState>((set, get) => {
  function endAccount(keepStorage = false) {
    const token = get().token;
    closeAccountRequests();
    set((state) => ({
      user: null,
      token: null,
      isAuthenticated: false,
      isLoading: false,
      sessionVersion: state.sessionVersion + 1,
      error: null,
    }));
    if (!keepStorage) clearStoredSession(token);
    return resetAccountState();
  }

  async function authenticate(request: () => Promise<{ user: User; token: string }>) {
    if (get().isLoading || get().isLoggingOut) return;
    set({ isLoading: true, error: null });
    const signal = getAccountSignal();
    try {
      await withAuthTransition(async () => {
        if (signal.aborted) return;
        const { user, token } = await request();
        if (signal.aborted) return;
        const sessionToken = token || null;
        if (sessionToken) localStorage.setItem("synapse_token", sessionToken);
        else localStorage.removeItem("synapse_token");
        localStorage.setItem("synapse_logged_in", "true");
        openAccountRequests(sessionToken);
        void resetAccountState();
        set((state) => ({
          token: sessionToken,
          user,
          isAuthenticated: true,
          isLoading: false,
          sessionVersion: state.sessionVersion + 1,
        }));
      });
    } catch (err: unknown) {
      if (!signal.aborted) set({ error: normalizeError(err).message, isLoading: false });
      throw err;
    }
  }

  return {
    user: null,
    token: null,
    isAuthenticated: false,
    isLoading: false,
    isLoggingOut: false,
    sessionVersion: 0,
    error: null,

    clearError: () => set({ error: null }),

    setUser: (user) => {
      if (get().isAuthenticated && get().user?.id === user.id) set({ user });
    },

    login: (email, password) =>
      authenticate(() => authApi.login(email, password, getOrCreateDeviceID(), "web")),

    register: (username, email, password) =>
      authenticate(() => authApi.register(username, email, password, getOrCreateDeviceID(), "web")),

    logout: () => {
      if (logoutPromise) return logoutPromise;
      const { token, isAuthenticated, isLoggingOut } = get();
      if (!isAuthenticated || isLoggingOut) return Promise.resolve();

      set({ isLoggingOut: true });
      const voiceDisconnected = endAccount(true);
      set({ isLoading: true });
      const signal = getAccountSignal();
      logoutPromise = (async () => {
        let message: string | undefined;
        try {
          await withAuthTransition(async () => {
            if (token === null && localStorage.getItem("synapse_token") !== null) {
              // A legacy cookie-only session has no bearer credential with
              // which to revoke the old account after another tab signs in.
              throw new Error("Browser session changed");
            }
            clearStoredSession(token);
            await authApi.logout(token);
          });
        } catch (error) {
          clearStoredSession(token);
          // An already-invalid session requires no further revocation.
          if (normalizeError(error).status !== 401) {
            message = "Signed out locally, but server session revocation could not be confirmed.";
          }
        } finally {
          await waitForVoiceDisconnect(voiceDisconnected);
          logoutPromise = null;
          if (!signal.aborted) {
            void resetAccountState();
            set({ isLoggingOut: false, isLoading: false });
            returnToLanding(message);
          }
        }
      })();
      return logoutPromise;
    },

    expireSession: () => {
      if (get().isLoggingOut) return;
      void endAccount();
      returnToLanding();
    },

    syncBrowserSession: () => {
      // A logout already in progress has its own captured credentials. Let it
      // finish before navigating to any new session another tab created.
      if (get().isLoggingOut) return;
      const token = localStorage.getItem("synapse_token");
      const hasSession = !!token || localStorage.getItem("synapse_logged_in") === "true";
      const state = get();
      if (token === state.token && hasSession === (state.isAuthenticated || state.isLoading))
        return;
      // Leave shared storage alone when a different tab created the new session.
      void endAccount(true);
      set({ isLoggingOut: false });
      returnToLanding();
    },

    fetchMe: async () => {
      set({ isLoading: true, error: null });
      const signal = getAccountSignal();
      try {
        const user = await authApi.getMe();
        if (!signal.aborted) {
          set((state) => ({
            user,
            isAuthenticated: true,
            isLoading: false,
            sessionVersion:
              !state.isAuthenticated || state.user?.id !== user.id
                ? state.sessionVersion + 1
                : state.sessionVersion,
          }));
        }
      } catch (error) {
        if (!signal.aborted) {
          // A temporary validation failure hides the account without erasing a
          // potentially valid session. Only a confirmed 401 expires credentials.
          void endAccount(true);
          const message = normalizeError(error).message;
          set({ error: message });
          useUIStore.getState().showToast(message, "error");
        }
      }
    },

    initAuth: async () => {
      if (typeof window === "undefined" || initialized) return;
      initialized = true;
      const token = localStorage.getItem("synapse_token");
      const loggedIn = localStorage.getItem("synapse_logged_in") === "true";
      if (!loggedIn && !token) return;
      openAccountRequests(token);
      set({ token, isLoading: true });
      await get().fetchMe();
    },
  };
});

setInvalidSessionHandler(() => useAuthStore.getState().expireSession());
