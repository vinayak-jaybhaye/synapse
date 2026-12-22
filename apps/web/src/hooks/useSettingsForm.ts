import { useState } from "react";

// Refresh untouched fields from the server without replacing local edits.
export function useSettingsForm<T extends Record<string, unknown>>(initialData: T) {
  const [edits, setEdits] = useState<Partial<T>>({});
  const data = { ...initialData, ...edits };
  const isDirty = Object.keys(edits).some((key) => !Object.is(data[key], initialData[key]));

  function handleChange<K extends keyof T>(key: K, value: T[K]) {
    setEdits((current) => {
      const next = { ...current };
      if (Object.is(value, initialData[key])) delete next[key];
      else next[key] = value;
      return next;
    });
  }

  return { data, isDirty, handleChange, reset: () => setEdits({}) };
}
