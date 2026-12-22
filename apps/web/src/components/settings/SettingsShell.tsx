"use client";

import * as Dialog from "@radix-ui/react-dialog";
import type { LucideIcon } from "lucide-react";
import { X } from "lucide-react";
import type { ReactNode } from "react";
import { SettingsGuard, UnsavedDialog, useSettingsNavigation } from "./SettingsGuard";
import { IconButton } from "../ui/Button";

export interface SettingsTab {
  id: string;
  label: string;
  icon: LucideIcon;
}

interface SettingsShellProps {
  title: string;
  subtitle?: string;
  tabs: SettingsTab[];
  activeTab: string;
  onTabChange: (tab: string) => void;
  onClose: () => void;
  children: ReactNode;
}

export default function SettingsShell({
  title,
  subtitle,
  tabs,
  activeTab,
  onTabChange,
  onClose,
  children,
}: SettingsShellProps) {
  const guard = useSettingsNavigation();
  const blocked = guard.busy || guard.uploading;
  return (
    <SettingsGuard.Provider value={guard}>
      <Dialog.Root
        open
        onOpenChange={(open) => {
          if (!open) guard.request(onClose);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="ui-dialog-overlay" />
          <Dialog.Content className="fixed inset-0 z-[51] flex flex-col overflow-hidden bg-bg-primary text-text-primary md:inset-5 md:m-auto md:max-h-[860px] md:max-w-[1120px] md:rounded-2xl md:border md:border-border-custom md:shadow-xl">
            <header className="ui-panel-header justify-between bg-bg-secondary px-4 sm:px-6">
              <div className="min-w-0">
                <Dialog.Title className="text-base font-semibold tracking-tight">
                  {title}
                </Dialog.Title>
                <Dialog.Description
                  className={subtitle ? "truncate text-xs text-text-muted" : "sr-only"}
                >
                  {subtitle || `Manage ${title.toLowerCase()}`}
                </Dialog.Description>
              </div>
              {guard.uploading && (
                <span role="status" className="ml-auto text-xs text-text-muted">
                  Uploading…
                </span>
              )}
              <Dialog.Close asChild>
                <IconButton disabled={blocked} label="Close Settings">
                  <X className="size-5" />
                </IconButton>
              </Dialog.Close>
            </header>
            <div className="flex min-h-0 flex-1 flex-col md:flex-row">
              <nav
                aria-label={title}
                className="flex shrink-0 gap-1 overflow-x-auto border-b border-border-custom bg-bg-secondary p-2 md:w-48 lg:w-56 md:flex-col md:overflow-y-auto md:border-b-0 md:border-r md:p-3"
              >
                {tabs.map(({ id, label, icon: Icon }) => (
                  <button
                    key={id}
                    type="button"
                    disabled={blocked}
                    onClick={() => id !== activeTab && guard.request(() => onTabChange(id))}
                    aria-current={activeTab === id ? "page" : undefined}
                    className="ui-nav-row w-auto shrink-0 whitespace-nowrap text-left md:w-full"
                  >
                    <Icon className="size-[18px] shrink-0 text-current" />
                    <span>{label}</span>
                  </button>
                ))}
              </nav>
              <div
                inert={guard.busy}
                aria-busy={guard.busy}
                className="settings-content @container/settings relative flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain p-4 sm:p-6"
              >
                {children}
              </div>
            </div>
            <UnsavedDialog />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </SettingsGuard.Provider>
  );
}
