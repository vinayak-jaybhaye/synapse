"use client";

import React from "react";
import { Accessibility } from "lucide-react";

export default function AccessibilityTab() {
  return (
    <div className="space-y-4">
      <div className="border-b border-border-custom pb-4">
        <div className="flex items-center gap-1.5">
          <Accessibility className="h-4 w-4 text-text-secondary" />
          <h3 className="ui-heading">Accessibility</h3>
        </div>
        <p className="text-xs text-text-muted mt-1.5">
          Keyboard navigation and display preferences.
        </p>
      </div>

      <div className="ui-card p-4 space-y-2">
        <h4 className="text-xs font-bold text-text-primary uppercase tracking-wider">
          Keyboard navigation
        </h4>
        <p className="text-xs text-text-secondary leading-relaxed">
          Press{" "}
          <code className="bg-bg-tertiary px-1 py-0.5 rounded border border-border-custom text-xs font-mono">
            Tab
          </code>{" "}
          to cycle through interactive elements, and use{" "}
          <code className="bg-bg-tertiary px-1 py-0.5 rounded border border-border-custom text-xs font-mono">
            Enter
          </code>{" "}
          or{" "}
          <code className="bg-bg-tertiary px-1 py-0.5 rounded border border-border-custom text-xs font-mono">
            Space
          </code>{" "}
          to trigger actions.
        </p>
      </div>
    </div>
  );
}
