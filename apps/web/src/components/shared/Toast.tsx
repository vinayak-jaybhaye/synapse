"use client";

import { useEffect } from "react";
import { Info, AlertCircle, CheckCircle2, X } from "lucide-react";
import { useUIStore } from "../../store/ui-store";
import { IconButton } from "../ui/Button";

export default function Toast() {
  const toast = useUIStore((s) => s.toast);
  const hideToast = useUIStore((s) => s.hideToast);
  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(hideToast, 5000);
    return () => clearTimeout(timer);
  }, [toast, hideToast]);
  if (!toast) return null;
  const Icon =
    toast.type === "error" ? AlertCircle : toast.type === "success" ? CheckCircle2 : Info;
  const color =
    toast.type === "error"
      ? "text-destructive"
      : toast.type === "success"
        ? "text-success"
        : "text-accent-text";
  return (
    <div
      key={toast.id}
      role={toast.type === "error" ? "alert" : "status"}
      className="fixed bottom-4 right-4 left-4 sm:left-auto z-[100] flex max-w-md items-start gap-3 rounded-xl border border-border-custom bg-bg-elevated p-3 shadow-lg animate-slide-up sm:w-[380px]"
    >
      <Icon className={`mt-1.5 size-5 shrink-0 ${color}`} />
      <p className="flex-1 pt-1.5 text-sm leading-relaxed text-text-primary">{toast.message}</p>
      <IconButton label="Dismiss notification" className="size-8" onClick={hideToast}>
        <X className="size-4" />
      </IconButton>
    </div>
  );
}
