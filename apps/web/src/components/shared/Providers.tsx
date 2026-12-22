"use client";

import React, { useState, useEffect, useLayoutEffect } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import {
  bindAccountQueryClient,
  createAccountQueryClient,
} from "../../services/query/accountClient";
import { useUIStore } from "../../store/ui-store";
import Toast from "./Toast";
import { useGateway } from "../../features/realtime/useGateway";
import { useBlockedUsers } from "../../services/query/useBlocks";
import { useAuthStore } from "../../store/auth-store";

function GatewayListener() {
  useGateway();
  return null;
}

function BlockedUsersListener() {
  useBlockedUsers();
  return null;
}

function AccountQueryProvider({
  children,
  sessionVersion,
}: {
  children: React.ReactNode;
  sessionVersion: number;
}) {
  const [queryClient] = useState(() => createAccountQueryClient(sessionVersion));
  useEffect(
    () => bindAccountQueryClient(queryClient, sessionVersion),
    [queryClient, sessionVersion],
  );

  return (
    <QueryClientProvider client={queryClient}>
      <GatewayListener />
      <BlockedUsersListener />
      <Toast />
      {children}
    </QueryClientProvider>
  );
}

export default function Providers({ children }: { children: React.ReactNode }) {
  const sessionVersion = useAuthStore((s) => s.sessionVersion);

  const theme = useUIStore((s) => s.theme);
  const fontSize = useUIStore((s) => s.fontSize);
  const fontFamily = useUIStore((s) => s.fontFamily);
  const messageDensity = useUIStore((s) => s.messageDensity);

  useLayoutEffect(() => {
    const root = document.documentElement;
    const classesToRemove = Array.from(root.classList).filter(
      (c) =>
        c.startsWith("theme-") ||
        c.startsWith("font-size-") ||
        c.startsWith("font-family-") ||
        c.startsWith("density-"),
    );
    root.classList.remove(...classesToRemove);

    root.classList.add(`theme-${theme}`);
    root.classList.add(`font-size-${fontSize}`);
    root.classList.add(`font-family-${fontFamily}`);
    root.classList.add(`density-${messageDensity}`);
    const meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
    if (meta) meta.content = getComputedStyle(root).getPropertyValue("--bg-primary").trim();
  }, [theme, fontSize, fontFamily, messageDensity]);

  return (
    <AccountQueryProvider key={sessionVersion} sessionVersion={sessionVersion}>
      {children}
    </AccountQueryProvider>
  );
}
