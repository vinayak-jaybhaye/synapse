import assert from "node:assert/strict";
import { resolveObjectURL } from "node:buffer";
import { afterEach, test } from "node:test";
import { useDraftStore, emptyDraft } from "../src/store/draft-store.ts";
import { encodeMentions, editMentions } from "../src/lib/draft-mentions.ts";

const state = useDraftStore.getState;
const sam = { start: 0, end: 4, userId: "10" };
const otherSam = { start: 5, end: 9, userId: "11" };
afterEach(() => state().clear());

test("equal labels encode only the selected occurrences, including after edits", () => {
  const text = "@Sam @Sam @Sam";
  const picked = editMentions("@Sam @s @Sam", [sam], text, 10, otherSam);
  assert.equal(encodeMentions(text, picked), "<@10> <@11> @Sam");
  const shortened = "@Sam @Sam";
  assert.equal(encodeMentions(shortened, editMentions(text, picked, shortened, 0)), "<@11> @Sam");
  assert.equal(encodeMentions(shortened, editMentions(text, picked, shortened, 5)), "<@10> @Sam");
  const updated = "🙂 " + text;
  assert.equal(
    encodeMentions(updated, editMentions(text, picked, updated, 3)),
    "🙂 <@10> <@11> @Sam",
  );
});

test("editing or extending a mention drops its identity", () => {
  assert.deepEqual(editMentions("@Sam", [sam], "@Sammy", 6), []);
  assert.deepEqual(editMentions("@Sam", [sam], "@Sim", 3), []);
  assert.deepEqual(editMentions("@Sam", [sam], "@Sam!", 5), [sam]);
});

test("late upload updates stay with their destination and preserve newer text", () => {
  const { update, updateUploads } = state();
  update("201", { text: "@Sam", mentions: [sam], uploads: [{ id: "1" }], reply: { id: "22" } });
  update("dm-10", { text: "@Sam" });
  update("voice-chat-201", { text: "call" });
  update("201", { text: "@Sam hi" });
  updateUploads("201", (uploads) => uploads.map((u) => ({ ...u, state: "UPLOADED" })));
  assert.deepEqual(state().drafts["201"], {
    text: "@Sam hi",
    mentions: [sam],
    reply: { id: "22" },
    uploads: [{ id: "1", state: "UPLOADED" }],
  });
  assert.deepEqual(state().drafts["dm-10"], { ...emptyDraft, text: "@Sam" });
  assert.deepEqual(state().drafts["voice-chat-201"], { ...emptyDraft, text: "call" });
  update("201", emptyDraft);
  assert.equal(state().drafts["201"], undefined);
});

test("account reset clears drafts and revokes previews", () => {
  const previewUrl = URL.createObjectURL(new Blob(["file"]));
  state().update("dm-10", { text: "private", uploads: [{ id: "1", previewUrl }] });
  state().clear();
  assert.equal(resolveObjectURL(previewUrl), undefined);
  assert.deepEqual(state().drafts, {});
});
