"use client";

import { logError } from "@/lib/logging";
import { useEffect } from "react";
import Link from "next/link";
import { AlertCircle, RotateCcw, Home } from "lucide-react";
import EmptyState from "../components/ui/EmptyState";
import { Button } from "../components/ui/Button";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    logError("[Error Page]", error);
  }, [error]);
  return (
    <main className="flex min-h-dvh items-center justify-center bg-bg-primary p-6">
      <EmptyState
        icon={AlertCircle}
        title="Something went wrong"
        description="We couldn't load this page. Try again or return to Synapse."
      >
        <Button variant="primary" onClick={reset}>
          <RotateCcw className="size-4" /> Try again
        </Button>
        <Link href="/" className="ui-button ui-button-secondary">
          <Home className="size-4" /> Home
        </Link>
      </EmptyState>
    </main>
  );
}
