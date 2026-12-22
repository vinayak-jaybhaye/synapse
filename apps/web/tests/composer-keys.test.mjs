import assert from "node:assert/strict";
import { test } from "node:test";
import { isComposing, mentionKey } from "../src/components/chat/composerKeys.ts";

test("IME candidate confirmation belongs to the input method even with mentions open", () => {
  for (const composition of [{ isComposing: true }, { isComposing: false, keyCode: 229 }]) {
    assert.equal(isComposing(composition), true);
    for (const key of ["Enter", "Escape", "Tab", "ArrowUp", "ArrowDown"]) {
      assert.equal(mentionKey({ key, ...composition }, true), undefined);
    }
  }
});

test("mention shortcuts preserve newlines, backward tabbing and empty searches", () => {
  for (const key of ["Enter", "Tab"]) {
    assert.equal(mentionKey({ key }, true), "select");
    assert.equal(mentionKey({ key, shiftKey: true }, true), undefined);
    assert.equal(mentionKey({ key }, false), undefined);
  }
  assert.equal(mentionKey({ key: "ArrowDown" }, true), "next");
  assert.equal(mentionKey({ key: "ArrowUp" }, true), "previous");
  assert.equal(mentionKey({ key: "Escape" }, false), "close");
});
