import { api } from "../../lib/api";
import { User, UserGuildDTO } from "../../types";

export interface AuthResponse {
  token: string;
  user: User;
}

export const authApi = {
  login: async (
    email: string,
    password: string,
    deviceId: string,
    platform: string,
    deviceName?: string,
  ): Promise<AuthResponse> => {
    const response = await api.post<AuthResponse>(
      "/auth/login",
      {
        email,
        password,
        device_id: deviceId,
        platform,
        device_name: deviceName,
      },
      { timeout: 15_000 },
    );
    return response.data;
  },

  register: async (
    username: string,
    email: string,
    password: string,
    deviceId: string,
    platform: string,
    deviceName?: string,
  ): Promise<AuthResponse> => {
    const response = await api.post<AuthResponse>(
      "/auth/register",
      {
        username,
        email,
        password,
        device_id: deviceId,
        platform,
        device_name: deviceName,
      },
      { timeout: 15_000 },
    );
    return response.data;
  },

  getMe: async (): Promise<User> => {
    const response = await api.get<User>("/users/@me");
    return response.data;
  },

  logout: async (token: string | null): Promise<void> => {
    await api.post(
      "/auth/logout",
      {},
      {
        headers: token ? { Authorization: `Bearer ${token}` } : undefined,
        timeout: 5_000,
      },
    );
  },

  getMeGuilds: async (): Promise<UserGuildDTO[]> => {
    const response = await api.get<UserGuildDTO[]>("/users/@me/guilds");
    return response.data;
  },

  createDM: async (recipientId: string): Promise<{ channel_id: string; recipient_id: string }> => {
    const response = await api.post<{
      channel_id: string;
      recipient_id: string;
    }>("/dms", {
      recipient_id: recipientId,
    });
    return response.data;
  },

  getDevices: async (): Promise<unknown[]> => {
    const response = await api.get<unknown[]>("/users/me/devices");
    return response.data;
  },

  getSessions: async (): Promise<{ sessions: unknown[]; current_session_id: string }> => {
    const response = await api.get<{ sessions: unknown[]; current_session_id: string }>(
      "/users/me/sessions",
    );
    return response.data;
  },

  deleteDevice: async (id: string): Promise<void> => {
    await api.delete(`/users/me/devices/${id}`);
  },

  deleteSession: async (id: string): Promise<void> => {
    await api.delete(`/users/me/sessions/${id}`);
  },
};
