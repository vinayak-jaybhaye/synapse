"use client";

import { useEffect } from "react";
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
      if (
        event.key === "synapse_token" ||
        event.key === "synapse_logged_in" ||
        event.key === null
      ) {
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
