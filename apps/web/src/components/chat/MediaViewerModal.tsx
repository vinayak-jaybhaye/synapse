/* eslint-disable @next/next/no-img-element */
"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import CustomVideoPlayer from "./CustomVideoPlayer";
import { IconButton } from "../ui/Button";

interface MediaViewerModalProps {
  url: string;
  fileName: string;
  isOpen: boolean;
  isVideo?: boolean;
  onClose: () => void;
}

export default function MediaViewerModal({
  url,
  fileName,
  isOpen,
  onClose,
  isVideo,
}: MediaViewerModalProps) {
  return (
    <Dialog.Root
      open={isOpen}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[80] bg-black/90" />
        <Dialog.Content
          className="fixed inset-0 z-[81] flex min-h-0 flex-col bg-black/80 text-white"
          onClick={(event) => {
            if (event.target === event.currentTarget) onClose();
          }}
        >
          <header className="flex min-h-16 shrink-0 items-center justify-between gap-4 border-b border-white/10 px-4">
            <Dialog.Title className="truncate text-sm font-medium">{fileName}</Dialog.Title>
            <Dialog.Description className="sr-only">Media preview</Dialog.Description>
            <Dialog.Close asChild>
              <IconButton
                label="Close media viewer"
                className="text-white hover:bg-white/10 hover:text-white"
              >
                <X className="size-5" />
              </IconButton>
            </Dialog.Close>
          </header>
          <div
            className="flex min-h-0 flex-1 items-center justify-center p-3 sm:p-6"
            onClick={(event) => {
              if (event.target === event.currentTarget) onClose();
            }}
            onContextMenu={(event) => event.preventDefault()}
          >
            {isVideo ? (
              <CustomVideoPlayer
                src={url}
                autoPlay
                maxHeightClass="max-h-[calc(100dvh-7rem)]"
                className="max-w-full rounded-xl"
              />
            ) : (
              <img
                src={url}
                alt={fileName}
                className="max-h-full max-w-full rounded-xl object-contain"
              />
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
