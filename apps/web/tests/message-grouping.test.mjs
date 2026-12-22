import { test } from "node:test";
import assert from "node:assert/strict";
import { messageGrouping } from "../src/components/chat/messageGrouping.ts";

const entry = { author_id: "1", created_at: "2026-12-22T12:00:00", deleted: false };

test("the first message and local midnight start a date section", () => {
  assert.equal(messageGrouping(undefined, entry), "day");
  assert.equal(
    messageGrouping(
      { ...entry, created_at: "2026-12-21T23:59:58" },
      { ...entry, created_at: "2026-12-22T00:00:01" },
    ),
    "day",
  );
});

test("only consecutive messages under five minutes apart share an author heading", () => {
  assert.equal(
    messageGrouping(entry, { ...entry, created_at: "2026-12-22T12:04:59" }),
    "continuation",
  );
  for (const change of [
    { created_at: "2026-12-22T12:05:00" },
    { created_at: "2026-12-22T11:59:59" },
    { author_id: "2" },
    { reply_to_message_id: "22" },
    { reply_preview: { id: "22" } },
    { deleted: true },
  ])
    assert.equal(messageGrouping(entry, { ...entry, ...change }), "author");
  assert.equal(messageGrouping({ ...entry, deleted: true }, entry), "author");
});
