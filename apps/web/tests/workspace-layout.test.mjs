import { test } from "node:test";
import assert from "node:assert/strict";
import {
  workspaceLayout,
  sidebarDragWidth,
  railWidth,
  conversationWidth,
} from "../src/components/layout/workspaceLayout.ts";

const defaults = {
  channelSidebarWidth: 256,
  membersSidebarWidth: 256,
  channelSidebarCollapsed: false,
  membersSidebarCollapsed: false,
};
const widest = Object.freeze({ ...defaults, channelSidebarWidth: 400, membersSidebarWidth: 480 });

test("members move to an overlay before navigation moves to a drawer", () => {
  assert.equal(workspaceLayout(1140, defaults).membersWidth, 256);
  assert.equal(workspaceLayout(1139, defaults).membersDrawer, true);
  assert.equal(workspaceLayout(1024, defaults).channelsWidth, 256);
  assert.equal(workspaceLayout(868, defaults).channelsWidth, 240);
  assert.equal(workspaceLayout(867, defaults).navigationDrawer, true);
});

test("saved widths are constrained temporarily and restored on expansion", () => {
  const narrow = workspaceLayout(1024, widest);
  assert.equal(narrow.channelsWidth, 396);
  assert.equal(narrow.membersWidth, 0);
  const wide = workspaceLayout(1508, widest);
  assert.equal(wide.channelsWidth, 400);
  assert.equal(wide.membersWidth, 480);
});

test("collapsed panels free space while remaining distinct from drawers", () => {
  const layout = workspaceLayout(1024, { ...defaults, channelSidebarCollapsed: true });
  assert.equal(layout.navigationDrawer, false);
  assert.equal(layout.channelsWidth, 0);
  assert.equal(layout.membersWidth, 256);
  assert.equal(
    workspaceLayout(1440, { ...defaults, membersSidebarCollapsed: true }).membersWidth,
    0,
  );
});

test("layout protects the center through continuous resizing and invalid saved sizes", () => {
  for (const prefs of [
    defaults,
    widest,
    { ...defaults, channelSidebarWidth: NaN, membersSidebarWidth: -5 },
  ]) {
    for (let width = 320; width <= 1920; width++) {
      const layout = workspaceLayout(width, prefs);
      const center =
        width -
        (layout.navigationDrawer ? 0 : railWidth) -
        layout.channelsWidth -
        layout.membersWidth;
      assert.ok(center >= Math.min(width, conversationWidth));
    }
  }
});

test("channel and member dividers collapse only after dragging beyond the minimum", () => {
  for (const [panel, min, direction] of [
    ["channels", 240, 1],
    ["members", 180, -1],
  ]) {
    const dragTo = (width) => sidebarDragWidth(panel, 320, direction * (width - 320));
    assert.equal(dragTo(360), 360);
    assert.equal(dragTo(min), min);
    assert.equal(dragTo(min - 23), min);
    assert.equal(dragTo(min - 24), 0);
    assert.equal(dragTo(0), 0);
  }
});
