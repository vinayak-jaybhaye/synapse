"use client";

import * as RadixDialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "../../lib/utils";
import { IconButton } from "./Button";

interface DialogProps {
  open: boolean;
  onClose: () => void;
  title: string;
  description?: string;
  children: ReactNode;
  className?: string;
  overlayClassName?: string;
}

export default function Dialog({
  open,
  onClose,
  title,
  description,
  children,
  className,
  overlayClassName,
}: DialogProps) {
  return (
    <RadixDialog.Root
      open={open}
      onOpenChange={(value) => {
        if (!value) onClose();
      }}
    >
      <RadixDialog.Portal>
        <RadixDialog.Overlay className={cn("ui-dialog-overlay", overlayClassName)} />
        <RadixDialog.Content className={cn("ui-dialog", className)}>
          <header className="ui-dialog-header">
            <div className="min-w-0">
              <RadixDialog.Title className="ui-heading text-xl">{title}</RadixDialog.Title>
              {description && (
                <RadixDialog.Description className="mt-1 text-sm text-text-muted">
                  {description}
                </RadixDialog.Description>
              )}
              {!description && (
                <RadixDialog.Description className="sr-only">{title}</RadixDialog.Description>
              )}
            </div>
            <RadixDialog.Close asChild>
              <IconButton label={`Close ${title}`}>
                <X className="size-5" />
              </IconButton>
            </RadixDialog.Close>
          </header>
          {children}
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}
