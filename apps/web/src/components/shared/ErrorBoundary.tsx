"use client";

import { AlertCircle, RotateCcw, Home } from "lucide-react";
import EmptyState from "../ui/EmptyState";
import { Button } from "../ui/Button";
import { logError } from "@/lib/logging";
import React, { Component, type ReactNode } from "react";

interface ErrorBoundaryProps {
  children: ReactNode;
  fallback?: ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
}

export default class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error) {
    // Future: send to error reporting service (Sentry, etc.)
    logError("[ErrorBoundary] Uncaught error", error);
  }

  handleReset = () => {
    this.setState({ hasError: false, error: null });
  };

  render() {
    if (this.state.hasError) {
      if (this.props.fallback) {
        return this.props.fallback;
      }

      return (
        <main className="flex min-h-dvh items-center justify-center bg-bg-primary p-6">
          <EmptyState
            icon={AlertCircle}
            title="Something went wrong"
            description="Try loading the workspace again."
          >
            <Button variant="primary" onClick={this.handleReset}>
              <RotateCcw className="size-4" /> Try again
            </Button>
            <Button onClick={() => (window.location.href = "/")}>
              <Home className="size-4" /> Home
            </Button>
          </EmptyState>
        </main>
      );
    }

    return this.props.children;
  }
}
