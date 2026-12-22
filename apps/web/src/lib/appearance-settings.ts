// The first option in each list is also the fallback for stale or invalid preferences.
export const appearanceSettings = {
  theme: ["synapse_theme", "theme-", ["dark", "light", "midnight", "oled"]],
  fontSize: ["synapse_font_size", "font-size-", ["normal", "compact", "large"]],
  fontFamily: ["synapse_font_family", "font-family-", ["geist", "inter", "system-ui"]],
  messageDensity: ["synapse_message_density", "density-", ["comfortable", "compact"]],
} as const;

export type Appearance = {
  [K in keyof typeof appearanceSettings]: (typeof appearanceSettings)[K][2][number];
};

export function readPreference(key: string) {
  try {
    return typeof window === "undefined" ? null : localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function readAppearance<K extends keyof Appearance>(key: K): Appearance[K] {
  const [storageKey, , choices] = appearanceSettings[key];
  const saved = readPreference(storageKey);
  return (choices.find((choice) => choice === saved) ?? choices[0]) as Appearance[K];
}

// Parser-blocking in the root layout so even the first painted frame uses the saved
// palette. Only static configuration is serialized. Stored values stay in the browser.
export const appearanceScript = `(() => {
  const root = document.documentElement;
  for (const [key, prefix, choices] of Object.values(${JSON.stringify(appearanceSettings)})) {
    let saved;
    try { saved = localStorage.getItem(key); } catch {}
    root.classList.add(prefix + (choices.includes(saved) ? saved : choices[0]));
  }
  const meta = document.createElement("meta");
  meta.name = "theme-color";
  meta.content = getComputedStyle(root).getPropertyValue("--bg-primary").trim();
  document.head.append(meta);
})();`;
