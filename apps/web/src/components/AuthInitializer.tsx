"use client";

import { useEffect } from "react";
import { isBrowserSessionStorageKey } from "../lib/api";
import { useAuthStore } from "../store/auth-store";
import { useUIStore } from "../store/ui-store";

export default function AuthInitializer() {
  useEffect(() => {
    const message = sessionStorage.getItem("synapse_logout_notice");
    if (message) {
      sessionStorage.removeItem("synapse_logout_notice");
      useUIStore.getState().showToast(message, "error");
    }
    useAuthStore.getState().initAuth();

    const onStorage = (event: StorageEvent) => {
      if (event.storageArea !== localStorage) return;
      if (isBrowserSessionStorageKey(event.key)) {
        useAuthStore.getState().syncBrowserSession();
      }
    };
    const onPageShow = (event: PageTransitionEvent) => {
      if (event.persisted) useAuthStore.getState().syncBrowserSession();
    };
    window.addEventListener("storage", onStorage);
    window.addEventListener("pageshow", onPageShow);
    return () => {
      window.removeEventListener("storage", onStorage);
      window.removeEventListener("pageshow", onPageShow);
    };
  }, []);

  return null;
}
