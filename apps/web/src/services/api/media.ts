import { api, getAccountSignal } from "../../lib/api";
import { UploadResponse } from "../../types";
import axios, { AxiosProgressEvent } from "axios";

export const mediaApi = {
  generateAvatarUploadUrl: async (payload: Record<string, unknown>): Promise<UploadResponse> => {
    const response = await api.post<UploadResponse>("/users/@me/avatars/upload-url", payload);
    return response.data;
  },

  generateUserBannerUploadUrl: async (
    payload: Record<string, unknown>,
  ): Promise<UploadResponse> => {
    const response = await api.post<UploadResponse>("/users/@me/banners/upload-url", payload);
    return response.data;
  },

  generateGuildIconUploadUrl: async (
    guildId: string,
    payload: Record<string, unknown>,
  ): Promise<UploadResponse> => {
    const response = await api.post<UploadResponse>(`/guilds/${guildId}/icons/upload-url`, payload);
    return response.data;
  },

  generateGuildBannerUploadUrl: async (
    guildId: string,
    payload: Record<string, unknown>,
  ): Promise<UploadResponse> => {
    const response = await api.post<UploadResponse>(
      `/guilds/${guildId}/banners/upload-url`,
      payload,
    );
    return response.data;
  },

  generateAttachmentUploadUrl: async (
    channelId: string,
    payload: {
      category: string;
      extension: string;
      file_name: string;
      size: number;
      content_type: string;
    },
  ): Promise<UploadResponse> => {
    const response = await api.post<UploadResponse>(
      `/channels/${channelId}/attachments/upload-url`,
      payload,
    );
    return response.data;
  },

  uploadFileToS3: async (
    url: string,
    file: File,
    onUploadProgress?: (progressEvent: AxiosProgressEvent) => void,
  ): Promise<void> => {
    let targetUrl = url;
    if (
      typeof window !== "undefined" &&
      window.location.hostname !== "localhost" &&
      window.location.hostname !== "127.0.0.1"
    ) {
      targetUrl = targetUrl
        .replace("localhost", window.location.hostname)
        .replace("127.0.0.1", window.location.hostname);
      if (window.location.protocol === "https:") {
        targetUrl = targetUrl.replace("http://", "https://");
      }
    }
    await axios.put(targetUrl, file, {
      headers: {
        "Content-Type": file.type || "application/octet-stream",
        "If-None-Match": "*",
      },
      onUploadProgress,
      signal: getAccountSignal(),
    });
  },

  markUploadComplete: async (uploadId: string): Promise<void> => {
    await api.post(`/media/uploads/${uploadId}/complete`);
  },

  cancelUpload: async (uploadId: string): Promise<void> => {
    await api.delete(`/media/uploads/${uploadId}`);
  },
};
