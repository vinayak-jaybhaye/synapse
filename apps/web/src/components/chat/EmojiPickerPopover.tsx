"use client";

import type { ComponentProps, RefObject } from "react";
import dynamic from "next/dynamic";
import * as Popover from "@radix-ui/react-popover";
import { Loader2 } from "lucide-react";
import { useUIStore } from "../../store/ui-store";

const Picker = dynamic(
  async () => {
    const [{ default: EmojiPicker }, { default: data }] = await Promise.all([
      import("@emoji-mart/react"),
      import("@emoji-mart/data/sets/15/native.json"),
    ]);
    return function BundledEmojiPicker(props: ComponentProps<typeof EmojiPicker>) {
      return <EmojiPicker {...props} data={data} />;
    };
  },
  {
    ssr: false,
    loading: () => (
      <div className="flex h-[350px] w-[320px] items-center justify-center bg-bg-elevated">
        <Loader2 className="size-6 animate-spin text-accent-text" />
      </div>
    ),
  },
);

interface EmojiPickerPopoverProps {
  open: boolean;
  onClose: () => void;
  onEmojiSelect: (emoji: { native: string }) => void;
  anchorRef: RefObject<HTMLButtonElement | null>;
}

export default function EmojiPickerPopover({
  open,
  onClose,
  onEmojiSelect,
  anchorRef,
}: EmojiPickerPopoverProps) {
  const theme = useUIStore((s) => s.theme);
  return (
    <Popover.Root
      open={open}
      onOpenChange={(value) => {
        if (!value) onClose();
      }}
    >
      <Popover.Anchor virtualRef={anchorRef as RefObject<HTMLButtonElement>} />
      <Popover.Portal>
        <Popover.Content
          side="top"
          align="center"
          sideOffset={8}
          collisionPadding={8}
          aria-label="Emoji picker"
          className="z-[70] w-[min(352px,calc(100vw-16px))] max-h-[calc(100dvh-24px)] overflow-auto rounded-xl border border-border-custom bg-bg-elevated shadow-lg"
          onEscapeKeyDown={() => anchorRef.current?.focus()}
          onInteractOutside={(event) => {
            if (anchorRef.current?.contains(event.target as Node)) event.preventDefault();
          }}
          onCloseAutoFocus={(event) => event.preventDefault()}
        >
          <Picker
            onEmojiSelect={onEmojiSelect}
            theme={theme === "light" ? "light" : "dark"}
            set="native"
            dynamicWidth
            previewPosition="none"
            skinTonePosition="none"
            navPosition="bottom"
          />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
