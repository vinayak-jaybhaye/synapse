import { useDraftStore } from "./draft-store";
import { useOutbox } from "./outbox-store";
import { create } from "zustand";
import { authApi } from "../services/api/auth";
import { withAuthTransition } from "../lib/auth-transition";
import {
  BROWSER_SESSION_KEY,
  closeAccountRequests,
  getAccountSignal,
  getBrowserSessionId,
  markBrowserSessionEnded,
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
  sessionId: string | null;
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

function removeLegacyCredentials(): boolean {
  const hadSession =
    localStorage.getItem("synapse_logged_in") === "true" ||
    localStorage.getItem("synapse_token") !== null;
  localStorage.removeItem("synapse_token");
  localStorage.removeItem("synapse_logged_in");
  return hadSession;
}

function resetAccountState(): Promise<void> {
  useOutbox.getState().clear();
  useDraftStore.getState().clear();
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

export const useAuthStore = create<AuthState>((set, get) => {
  function endAccount(keepStorage = false) {
    const sessionId = get().sessionId;
    closeAccountRequests();
    set((state) => ({
      user: null,
      sessionId: null,
      isAuthenticated: false,
      isLoading: false,
      sessionVersion: state.sessionVersion + 1,
      error: null,
    }));
    if (!keepStorage && sessionId) markBrowserSessionEnded(sessionId);
    return resetAccountState();
  }

  async function authenticate(request: () => Promise<{ user: User; session_id: string }>) {
    if (get().isLoading || get().isLoggingOut) return;
    set({ isLoading: true, error: null });
    const signal = getAccountSignal();
    try {
      await withAuthTransition(async () => {
        if (signal.aborted) return;
        const { user, session_id: sessionId } = await request();
        if (signal.aborted) return;
        // Confirm the HTTP-only cookie was accepted for this browser before
        // exposing account state or connecting to the gateway.
        if ((await authApi.sessionIdentity()) !== sessionId) {
          throw new Error("Browser session could not be established");
        }
        if (signal.aborted) return;
        localStorage.setItem(BROWSER_SESSION_KEY, sessionId);
        removeLegacyCredentials();
        openAccountRequests(sessionId);
        void resetAccountState();
        set((state) => ({
          sessionId,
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
    sessionId: null,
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
      const { sessionId, isAuthenticated, isLoggingOut } = get();
      if (!sessionId || !isAuthenticated || isLoggingOut) return Promise.resolve();

      set({ isLoggingOut: true });
      const voiceDisconnected = endAccount();
      set({ isLoading: true });
      const signal = getAccountSignal();
      logoutPromise = (async () => {
        let message: string | undefined;
        try {
          await withAuthTransition(async () => {
            // Always send the originally captured public ID. If the
            // cookie has changed, the server cannot revoke the newer login.
            await authApi.logout(sessionId);
          });
        } catch (error) {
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
      const sessionId = getBrowserSessionId();
      const state = get();
      if (sessionId === state.sessionId) return;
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
      const hadLegacySession = removeLegacyCredentials();
      let sessionId = getBrowserSessionId();
      if (!sessionId && !hadLegacySession) return;

      set({ isLoading: true });
      if (!sessionId) {
        // Older versions kept a bearer token in storage. Remove it regardless
        // of the result, and recover only through the existing HTTP-only cookie.
        const signal = getAccountSignal();
        try {
          sessionId = await withAuthTransition(async () => {
            const current = getBrowserSessionId();
            if (current) return current;
            const discovered = await authApi.sessionIdentity();
            if (!signal.aborted) localStorage.setItem(BROWSER_SESSION_KEY, discovered);
            return discovered;
          });
        } catch (error) {
          if (!signal.aborted) set({ isLoading: false, error: normalizeError(error).message });
          return;
        }
        if (signal.aborted) return;
      }
      openAccountRequests(sessionId);
      set({ sessionId });
      await get().fetchMe();
    },
  };
});

setInvalidSessionHandler(() => useAuthStore.getState().expireSession());
