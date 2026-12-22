"use client";

import React from "react";
import {
  useUIStore,
  ThemeType,
  FontSize,
  FontFamily,
  MessageDensity,
} from "../../../store/ui-store";
import { Check, Hash, Type, AlignJustify, Eye } from "lucide-react";

const themes: { id: ThemeType; label: string; description: string }[] = [
  { id: "dark", label: "Dark", description: "Graphite" },
  { id: "light", label: "Light", description: "Clean white" },
  { id: "midnight", label: "Midnight", description: "Blue slate" },
  { id: "oled", label: "OLED", description: "True black" },
];

const families: { id: FontFamily; label: string; font: string }[] = [
  { id: "geist", label: "Geist", font: "var(--font-geist-sans), system-ui, sans-serif" },
  { id: "inter", label: "Inter", font: "var(--font-inter), system-ui, sans-serif" },
  { id: "system-ui", label: "System", font: "system-ui, sans-serif" },
];

const sizes: { id: FontSize; label: string; size: string }[] = [
  { id: "compact", label: "Compact", size: "13px" },
  { id: "normal", label: "Normal", size: "14px" },
  { id: "large", label: "Large", size: "16px" },
];

function ThemePreview({ theme }: { theme: ThemeType }) {
  return (
    <div
      aria-hidden="true"
      className={`theme-${theme} flex h-[84px] overflow-hidden rounded-lg border border-border-custom bg-bg-primary text-text-primary`}
    >
      <div className="flex w-7 shrink-0 flex-col items-center gap-1.5 bg-bg-tertiary pt-2 border-r border-border-custom">
        <div className="h-3.5 w-3.5 rounded-[5px] bg-accent" />
        <div className="h-3 w-3 rounded-[4px] community-avatar community-tone-teal" />
        <div className="h-3 w-3 rounded-[4px] community-avatar community-tone-berry" />
      </div>
      <div className="flex w-[30%] shrink-0 flex-col gap-2 bg-bg-secondary border-r border-border-custom px-1.5 pt-2.5">
        <div className="h-1 w-4/5 rounded-full bg-text-secondary/60" />
        <div className="flex h-3 items-center gap-0.5 rounded bg-surface-selected px-1">
          <Hash className="h-2 w-2 text-accent-text shrink-0" />
          <div className="h-0.5 flex-1 rounded-full bg-accent-text/80" />
        </div>
        <div className="h-0.5 w-3/4 rounded-full bg-text-muted/70" />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2 px-2 pt-2">
        <div className="h-1 w-2/3 rounded-full bg-text-primary/70" />
        <div className="flex items-center gap-1.5">
          <div className="h-3.5 w-3.5 shrink-0 rounded-full community-avatar community-tone-amber" />
          <div className="flex-1 space-y-1">
            <div className="h-1 w-2/3 rounded-full bg-text-secondary/75" />
            <div className="h-0.5 w-full rounded-full bg-text-muted/55" />
          </div>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="h-3.5 w-3.5 shrink-0 rounded-full community-avatar community-tone-blue" />
          <div className="flex-1 space-y-1">
            <div className="h-1 w-1/2 rounded-full bg-text-secondary/75" />
            <div className="h-0.5 w-4/5 rounded-full bg-text-muted/55" />
          </div>
        </div>
        <div className="mt-auto mb-2 h-3 rounded border border-border-custom bg-bg-secondary" />
      </div>
    </div>
  );
}

const choice =
  "flex min-h-10 items-center justify-center gap-2 rounded-lg border px-3 py-2 text-sm font-medium transition-colors cursor-pointer";
const selected = "border-accent-border bg-accent-muted text-accent-text";
const unselected =
  "border-border-custom bg-bg-primary text-text-secondary hover:bg-surface-hover hover:text-text-primary";

export default function AppearanceTab() {
  const {
    theme,
    setTheme,
    fontSize,
    setFontSize,
    fontFamily,
    setFontFamily,
    messageDensity,
    setMessageDensity,
  } = useUIStore();

  return (
    <div className="space-y-4 sm:space-y-5">
      <div className="border-b border-border-custom pb-4">
        <div className="flex items-center gap-2">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-accent-muted text-accent-text">
            <Eye className="h-4 w-4" />
          </span>
          <h3 className="text-lg font-semibold tracking-tight text-text-primary">Appearance</h3>
        </div>
        <p className="mt-2 text-sm text-text-muted">
          Choose a theme, typeface, and message spacing that feel right for you.
        </p>
      </div>

      <section aria-labelledby="appearance-themes" className="space-y-3">
        <h4 id="appearance-themes" className="text-sm font-semibold text-text-primary">
          Color theme
        </h4>
        <div className="grid grid-cols-2 gap-3 @[40rem]/settings:grid-cols-4">
          {themes.map((option) => (
            <button
              key={option.id}
              type="button"
              onClick={() => setTheme(option.id)}
              aria-pressed={theme === option.id}
              className={`relative flex min-w-0 flex-col gap-2 rounded-xl border p-2 text-left transition-colors cursor-pointer ${theme === option.id ? "border-accent-border bg-accent-muted" : "border-border-custom bg-bg-secondary hover:bg-surface-hover"}`}
            >
              <ThemePreview theme={option.id} />
              <div className="flex items-center justify-between gap-1 px-1 pb-0.5">
                <div className="min-w-0">
                  <div className="text-sm font-semibold text-text-primary truncate">
                    {option.label}
                  </div>
                  <div className="text-xs text-text-muted truncate">{option.description}</div>
                </div>
                <span
                  className={`flex h-4 w-4 shrink-0 items-center justify-center rounded-full border ${theme === option.id ? "border-accent bg-accent text-accent-foreground" : "border-border-custom bg-bg-primary"}`}
                >
                  {theme === option.id && <Check className="h-3 w-3" strokeWidth={2.5} />}
                </span>
              </div>
            </button>
          ))}
        </div>
      </section>

      <section
        aria-labelledby="appearance-typography"
        className="space-y-4 rounded-xl border border-border-custom bg-bg-secondary/65 p-4"
      >
        <h4
          id="appearance-typography"
          className="flex items-center gap-2 text-sm font-semibold text-text-primary"
        >
          <Type className="h-4 w-4 text-accent-text" />
          Typography
        </h4>
        <div className="space-y-2">
          <p className="text-xs text-text-secondary">Font family</p>
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,5rem),1fr))] gap-2">
            {families.map((family) => (
              <button
                type="button"
                key={family.id}
                onClick={() => setFontFamily(family.id)}
                aria-pressed={fontFamily === family.id}
                style={{ fontFamily: family.font }}
                className={`${choice} ${fontFamily === family.id ? selected : unselected}`}
              >
                {family.label}
              </button>
            ))}
          </div>
        </div>
        <div className="space-y-2">
          <p className="text-xs text-text-secondary">Font size</p>
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,5rem),1fr))] gap-2">
            {sizes.map((size) => (
              <button
                type="button"
                key={size.id}
                onClick={() => setFontSize(size.id)}
                aria-pressed={fontSize === size.id}
                className={`${choice} flex-col gap-1 ${fontSize === size.id ? selected : unselected}`}
              >
                <span className="font-semibold" style={{ fontSize: size.size }}>
                  Aa
                </span>
                <span className="text-xs">{size.label}</span>
              </button>
            ))}
          </div>
        </div>
        <div className="rounded-lg border border-border-custom bg-bg-primary p-3 leading-relaxed">
          <div className="flex items-baseline gap-2">
            <span className="font-semibold text-text-primary">Alex</span>
            <span className="text-xs text-text-muted">10:24 AM</span>
          </div>
          <p className="ui-reading text-text-secondary">Hey, anyone around for a quick chat?</p>
        </div>
      </section>

      <section
        aria-labelledby="appearance-density"
        className="space-y-3 rounded-xl border border-border-custom bg-bg-secondary/65 p-4"
      >
        <h4
          id="appearance-density"
          className="flex items-center gap-2 text-sm font-semibold text-text-primary"
        >
          <AlignJustify className="h-4 w-4 text-accent-text" />
          Message density
        </h4>
        <div className="grid grid-cols-2 gap-2">
          {(["compact", "comfortable"] as MessageDensity[]).map((density) => (
            <button
              type="button"
              key={density}
              onClick={() => setMessageDensity(density)}
              aria-pressed={messageDensity === density}
              className={`${choice} flex-col items-stretch gap-2 ${messageDensity === density ? selected : unselected}`}
            >
              <div
                className={`flex flex-col rounded-md bg-bg-secondary p-2 ${density === "compact" ? "gap-1" : "gap-2.5"}`}
                aria-hidden="true"
              >
                {["community-tone-teal", "community-tone-berry"].map((tone) => (
                  <div className="flex items-center gap-2" key={tone}>
                    <span className={`community-avatar ${tone} h-4 w-4 shrink-0 rounded-full`} />
                    <span className="h-1 flex-1 rounded-full bg-text-muted/50" />
                  </div>
                ))}
              </div>
              <span className="capitalize">{density}</span>
            </button>
          ))}
        </div>
      </section>
    </div>
  );
}
