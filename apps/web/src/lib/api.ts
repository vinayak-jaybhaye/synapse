import axios, { AxiosError, CanceledError, InternalAxiosRequestConfig } from "axios";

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

export function getApiUrl(): string {
  let url = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api";
  if (!url.endsWith("/v1")) {
    url = url + "/v1";
  }
  if (
    typeof window !== "undefined" &&
    window.location.hostname !== "localhost" &&
    window.location.hostname !== "127.0.0.1"
  ) {
    url = url
      .replace("localhost", window.location.hostname)
      .replace("127.0.0.1", window.location.hostname);
    if (window.location.protocol === "https:") {
      url = url.replace("http://", "https://");
    }
  }
  return url;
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
let account = { active: false, token: null as string | null, controller: new AbortController() };
let invalidSessionHandler: (() => void) | undefined;

export function closeAccountRequests(): void {
  account.controller.abort();
  account = { active: false, token: null, controller: new AbortController() };
}

export function openAccountRequests(token: string | null): void {
  closeAccountRequests();
  account.active = true;
  account.token = token;
}

export function getAccountSignal(): AbortSignal {
  return account.controller.signal;
}

export function setInvalidSessionHandler(handler: () => void): void {
  invalidSessionHandler = handler;
}

type AccountRequestConfig = InternalAxiosRequestConfig & { accountSignal?: AbortSignal };

function isAuthEndpoint(url?: string): boolean {
  return url === "/auth/login" || url === "/auth/register" || url === "/auth/logout";
}

function canceledAccountRequest(): CanceledError<unknown> {
  return new CanceledError("Account session changed");
}

function accountMatchesBrowser(): boolean {
  const storedToken = localStorage.getItem("synapse_token");
  const loggedIn = localStorage.getItem("synapse_logged_in") === "true";
  return account.active && account.token === storedToken && (!!storedToken || loggedIn);
}

api.interceptors.request.use((config: AccountRequestConfig) => {
  config.baseURL = getApiUrl();
  if (typeof window === "undefined") return config;

  if (!isAuthEndpoint(config.url)) {
    // Storage can change before another tab's storage event is delivered. Do
    // not attach its new token to requests originating from the old account.
    if (!accountMatchesBrowser()) {
      throw canceledAccountRequest();
    }
    if (account.token) config.headers.Authorization = `Bearer ${account.token}`;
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
    if (error.response?.status === 401 && !isAuthEndpoint(config?.url) && account.active) {
      invalidSessionHandler?.();
    }
    return Promise.reject(error);
  },
);
