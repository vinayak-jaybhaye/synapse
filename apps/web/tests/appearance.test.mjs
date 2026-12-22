import assert from "node:assert/strict";
import { test } from "node:test";
import { runInNewContext } from "node:vm";
import {
  appearanceScript,
  appearanceSettings,
  readAppearance,
} from "../src/lib/appearance-settings.ts";

function firstPaint(getItem) {
  const classes = [];
  const head = [];
  runInNewContext(appearanceScript, {
    localStorage: { getItem },
    document: {
      documentElement: { classList: { add: (value) => classes.push(value) } },
      createElement: () => ({}),
      head: { append: (element) => head.push(element) },
    },
    getComputedStyle: () => ({
      getPropertyValue: (key) => {
        assert.equal(key, "--bg-primary");
        return classes.includes("theme-light") ? " #ffffff " : "#1a1b20";
      },
    }),
  });
  return { classes, head };
}

test("first paint applies all saved appearance settings before reading browser color", () => {
  const values = {
    synapse_theme: "light",
    synapse_font_size: "large",
    synapse_font_family: "system-ui",
    synapse_message_density: "compact",
  };
  const { classes, head } = firstPaint((key) => values[key]);
  assert.deepEqual(classes, [
    "theme-light",
    "font-size-large",
    "font-family-system-ui",
    "density-compact",
  ]);
  assert.deepEqual(head, [{ name: "theme-color", content: "#ffffff" }]);
});

test("missing, stale and blocked storage use the same defaults as server rendering", () => {
  const defaults = Object.entries(appearanceSettings).map(
    ([key, [, prefix]]) => prefix + readAppearance(key),
  );
  for (const getItem of [
    () => null,
    () => "invalid class",
    () => {
      throw new Error("Storage disabled");
    },
  ]) {
    assert.deepEqual(firstPaint(getItem).classes, defaults);
  }
});
