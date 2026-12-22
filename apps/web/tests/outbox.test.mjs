import { resolveObjectURL } from "node:buffer";
import { afterEach, test } from "node:test";
import assert from "node:assert/strict";
import { useOutbox } from "../src/store/outbox-store.ts";

const store = useOutbox.getState;
const item = {
  id: "first",
  destination: "dm-23",
  text: "@Sam hello",
  content: "<@23> hello",
  mentions: [{ start: 0, end: 4, userId: "23" }],
  uploads: [{ uploadId: "123" }],
  reply: { id: "456" },
};
const failure = { uncertain: false, reason: "Rejected" };

afterEach(() => store().clear());

test("retry preserves the submitted payload and ignores duplicate attempts", () => {
  assert.equal(store().start(item), true);
  store().fail(item.id, failure);
  const failed = store().items[0];
  assert.deepEqual(failed, { ...item, failure });
  assert.equal(store().start(failed), true);
  assert.equal(store().start(failed), false);
  assert.deepEqual(store().items, [{ ...item, failure: undefined }]);
});

test("out-of-order results leave other messages intact", () => {
  store().start(item);
  store().start({ ...item, id: "next" });
  store().remove("next");
  store().fail(item.id, failure);
  assert.deepEqual(store().items, [{ ...item, failure }]);
});

test("account cleanup releases local previews and ignores late failures", () => {
  const previewUrl = URL.createObjectURL(new Blob(["preview"]));
  store().start({ ...item, uploads: [{ previewUrl }] });
  store().clear();
  store().fail(item.id, failure);
  assert.deepEqual(store().items, []);
  assert.equal(resolveObjectURL(previewUrl), undefined);
});
