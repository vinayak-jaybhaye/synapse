/* eslint-disable @next/next/no-img-element */
"use client";
import { logError } from "@/lib/logging";
import React, { useState, useRef } from "react";
import { useSettingsGuard } from "./SettingsGuard";
import { Camera, X, RefreshCw } from "lucide-react";
import { mediaApi } from "../../services/api/media";
import { getAccountSignal, normalizeError } from "../../lib/api";

export type UploadCategory = "avatar" | "banner" | "guild-icon" | "guild-banner";

interface MediaUploadControlProps {
  category: UploadCategory;
  guildId?: string;
  currentUrl?: string | null;
  onUploadSuccess: (uploadId: string, url: string) => void;
  onRemove: () => void;
  aspectRatio?: "square" | "video"; // banner vs icon
  disabled?: boolean;
}

export default function MediaUploadControl({
  category,
  guildId,
  currentUrl,
  onUploadSuccess,
  onRemove,
  aspectRatio = "square",
  disabled = false,
}: MediaUploadControlProps) {
  const { beginUpload } = useSettingsGuard();
  const [isUploading, setIsUploading] = useState(false);
  const [progress, setProgress] = useState(0);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const displayUrl = previewUrl || currentUrl;

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const signal = getAccountSignal();

    // Reset error
    setError(null);
    setIsUploading(true);
    setProgress(0);

    // Validate size before doing anything
    const MB = 1024 * 1024;
    let maxSize = 10 * MB; // default 10MB for avatar, guild-icon
    if (category === "banner" || category === "guild-banner") {
      maxSize = 20 * MB;
    }

    if (file.size > maxSize) {
      setError(`File is too large (max ${maxSize / MB}MB)`);
      setIsUploading(false);
      return;
    }

    // Create a local preview immediately
    const localUrl = URL.createObjectURL(file);
    setPreviewUrl(localUrl);
    const finish = beginUpload();

    try {
      const extMatch = file.name.match(/(\.[^.]+)$/);
      const extension = extMatch ? extMatch[1] : "";

      const payload = {
        category,
        extension,
        file_name: file.name,
        size: file.size,
        content_type: file.type || "application/octet-stream",
      };

      let uploadInfo;
      if (category === "avatar") {
        uploadInfo = await mediaApi.generateAvatarUploadUrl(payload);
      } else if (category === "banner") {
        uploadInfo = await mediaApi.generateUserBannerUploadUrl(payload);
      } else if (category === "guild-icon" && guildId) {
        uploadInfo = await mediaApi.generateGuildIconUploadUrl(guildId, payload);
      } else if (category === "guild-banner" && guildId) {
        uploadInfo = await mediaApi.generateGuildBannerUploadUrl(guildId, payload);
      } else {
        throw new Error("Invalid category or missing guild ID");
      }

      const { upload_url, upload_id } = uploadInfo;
      if (signal.aborted) return;

      await mediaApi.uploadFileToS3(upload_url, file, (progressEvent) => {
        if (progressEvent.total) {
          setProgress((progressEvent.loaded * 100) / progressEvent.total);
        }
      });
      if (signal.aborted) return;

      // Mark the upload as completed on the backend
      await mediaApi.markUploadComplete(upload_id);
      if (signal.aborted) return;

      // Pass the upload ID back
      onUploadSuccess(upload_id, localUrl);
    } catch (err: unknown) {
      if (signal.aborted) return;
      logError("Upload failed", err);
      setError(normalizeError(err).message);

      if (localUrl) URL.revokeObjectURL(localUrl);
    } finally {
      finish();
      setPreviewUrl(null);
      if (signal.aborted) URL.revokeObjectURL(localUrl);
      setIsUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = "";
    }
  };

  const handleRemoveClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    e.preventDefault();
    setPreviewUrl(null);
    onRemove();
  };

  const mediaLabel = aspectRatio === "square" ? "image" : "banner";
  const containerClass =
    aspectRatio === "square"
      ? "w-24 h-24 rounded-full overflow-hidden"
      : "w-full h-32 rounded-lg overflow-hidden";

  return (
    <div className="relative flex flex-col items-center">
      <input
        type="file"
        ref={fileInputRef}
        className="hidden"
        accept="image/png,image/jpeg,image/webp,image/gif"
        onChange={handleFileChange}
        disabled={disabled || isUploading}
      />

      <div className="relative w-full flex justify-center">
        <button
          type="button"
          disabled={disabled || isUploading}
          aria-label={`${displayUrl ? "Change" : "Upload"} ${mediaLabel}`}
          className={`relative border border-dashed border-border-custom bg-bg-tertiary flex items-center justify-center cursor-pointer group hover:border-accent-border transition-colors ${containerClass} ${disabled || isUploading ? "opacity-70 pointer-events-none" : ""}`}
          onClick={() => fileInputRef.current?.click()}
        >
          {displayUrl ? (
            <img src={displayUrl} alt="Preview" className="w-full h-full object-cover" />
          ) : (
            <div className="flex flex-col items-center justify-center text-text-muted group-hover:text-text-primary transition-colors">
              <Camera className="size-6 mb-1" />
              <span className="px-2 text-xs font-medium">Upload {mediaLabel}</span>
            </div>
          )}

          {/* Hover overlay */}
          {!disabled && !isUploading && (
            <div className="absolute inset-0 bg-black/50 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100 pointer-coarse:opacity-100 flex items-center justify-center transition-opacity">
              <span className="text-white text-xs font-medium">Change</span>
            </div>
          )}

          {/* Upload Progress Overlay */}
          {isUploading && (
            <div className="absolute inset-0 bg-black/70 flex flex-col items-center justify-center p-4">
              <div className="w-full h-1.5 bg-bg-tertiary rounded-full overflow-hidden mb-1">
                <div className="h-full bg-accent rounded-full" style={{ width: `${progress}%` }} />
              </div>
              <span className="text-white text-xs">{Math.round(progress)}%</span>
            </div>
          )}
        </button>
        {/* Remove Button */}
        {displayUrl && !disabled && !isUploading && (
          <button
            type="button"
            className="absolute top-1 right-1 flex size-8 items-center justify-center rounded-lg bg-bg-elevated border border-border-custom text-destructive hover:bg-destructive/10"
            aria-label="Remove image"
            onClick={handleRemoveClick}
            title="Remove image"
          >
            <X className="w-3 h-3" />
          </button>
        )}
      </div>

      {error && (
        <div className="mt-2 text-destructive text-xs flex items-center gap-1 bg-destructive/10 px-2 py-1 rounded">
          <RefreshCw className="w-3 h-3" />
          {error}
        </div>
      )}
    </div>
  );
}
