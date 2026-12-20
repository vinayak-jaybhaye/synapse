import axios, { AxiosError, CanceledError, InternalAxiosRequestConfig } from "axios";
import { browserEndpoint } from "./endpoints";

// ─── API Error Type ──────────────────────────────────────────────────────────

export interface ApiError {
  message: string;
  status: number;
  code?: string;
}

/**
 * Normalize any error thrown by Axios into a consistent ApiError.
 */
export function normalizeError(error: unknown): ApiError {
  if (axios.isAxiosError(error)) {
    const axiosErr = error as AxiosError<{ error?: string; message?: string }>;
    const data = axiosErr.response?.data;
    return {
      message: data?.error || data?.message || axiosErr.message || "Request failed",
      status: axiosErr.response?.status || 0,
      code: axiosErr.code,
    };
  }
  if (error instanceof Error) {
    return { message: error.message, status: 0 };
  }
  return { message: "An unknown error occurred", status: 0 };
}

// ─── Axios Instance ──────────────────────────────────────────────────────────

export const BROWSER_SESSION_KEY = "synapse_session_id";
const ENDED_SESSION_PREFIX = "synapse_session_ended:";

// End a particular public session ID without deleting the shared active
// marker, which another tab may replace concurrently.
export function markBrowserSessionEnded(sessionId: string): void {
  localStorage.setItem(ENDED_SESSION_PREFIX + sessionId, "1");
}

export function getBrowserSessionId(): string | null {
  const sessionId = localStorage.getItem(BROWSER_SESSION_KEY);
  if (!sessionId || localStorage.getItem(ENDED_SESSION_PREFIX + sessionId)) return null;
  return sessionId;
}

export function isBrowserSessionStorageKey(key: string | null): boolean {
  return key === null || key === BROWSER_SESSION_KEY || key.startsWith(ENDED_SESSION_PREFIX);
}

export function getApiUrl(): string {
  let url = (process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api").replace(/\/$/, "");
  if (!url.endsWith("/v1")) url += "/v1";
  return browserEndpoint(url);
}

export const api = axios.create({
  baseURL: getApiUrl(),
  headers: {
    "Content-Type": "application/json",
  },
  withCredentials: true,
});

// Bind API requests to the account active in this document. Closing the scope
// cancels outstanding requests, including responses from a former session.
let account = {
  active: false,
  sessionId: null as string | null,
  controller: new AbortController(),
};
let invalidSessionHandler: (() => void) | undefined;

export function closeAccountRequests(): void {
  account.controller.abort();
  account = { active: false, sessionId: null, controller: new AbortController() };
}

export function openAccountRequests(sessionId: string): void {
  closeAccountRequests();
  account.active = true;
  account.sessionId = sessionId;
}

export function getAccountSignal(): AbortSignal {
  return account.controller.signal;
}

export function setInvalidSessionHandler(handler: () => void): void {
  invalidSessionHandler = handler;
}

type AccountRequestConfig = InternalAxiosRequestConfig & { accountSignal?: AbortSignal };

function isAuthEndpoint(url?: string): boolean {
  return (
    url === "/auth/login" ||
    url === "/auth/register" ||
    url === "/auth/logout" ||
    url === "/auth/session"
  );
}

function canceledAccountRequest(): CanceledError<unknown> {
  return new CanceledError("Account session changed");
}

function accountMatchesBrowser(): boolean {
  return (
    account.active && account.sessionId !== null && account.sessionId === getBrowserSessionId()
  );
}

api.interceptors.request.use((config: AccountRequestConfig) => {
  config.baseURL = getApiUrl();
  if (typeof window === "undefined") return config;

  if (!isAuthEndpoint(config.url)) {
    // Storage can change before another tab's storage event is delivered. Do
    // not let requests from the old account use the new cookie. The server
    // independently checks the session ID against the authenticated cookie.
    if (!accountMatchesBrowser()) {
      throw canceledAccountRequest();
    }
    config.headers.set("X-Session-ID", account.sessionId);
  }
  const signal = getAccountSignal();
  config.accountSignal = signal;
  config.signal = config.signal ? AbortSignal.any([signal, config.signal as AbortSignal]) : signal;
  return config;
});

api.interceptors.response.use(
  (response) => {
    const config = response.config as AccountRequestConfig;
    if (
      config.accountSignal?.aborted ||
      (config.accountSignal && !isAuthEndpoint(config.url) && !accountMatchesBrowser())
    ) {
      throw canceledAccountRequest();
    }
    return response;
  },
  (error: AxiosError) => {
    const config = error.config as AccountRequestConfig | undefined;
    if (
      config?.accountSignal?.aborted ||
      (config?.accountSignal && !isAuthEndpoint(config.url) && !accountMatchesBrowser())
    ) {
      return Promise.reject(canceledAccountRequest());
    }
    const sessionMismatch =
      error.response?.status === 409 &&
      (error.response.data as { code?: string } | undefined)?.code === "SESSION_MISMATCH";
    if (
      (error.response?.status === 401 || sessionMismatch) &&
      !isAuthEndpoint(config?.url) &&
      account.active
    ) {
      invalidSessionHandler?.();
    }
    return Promise.reject(error);
  },
);
