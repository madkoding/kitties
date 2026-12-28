import assert from "node:assert/strict";
import { test } from "node:test";
import type { Session } from "../src/api.ts";
import { reviewState, takesUltracode, ultracodeCommand, ultracodeText } from "../src/ultracode.ts";

test("only the person's own chats take ultracode", () => {
  const chat = { id: "c1", title: "x", members: ["a"] } as Session;
  assert.equal(takesUltracode(chat), true);
  for (const other of [{ exposed: true }, { goal: "g1" }, { owner: "a1" }, { depth: 1 }]) {
    assert.equal(takesUltracode({ ...chat, ...other }), false);
  }
});

test("the command turns it on and off, and a task after it is a message", () => {
  assert.equal(ultracodeCommand("/ultracode", false), true);
  assert.equal(ultracodeCommand("/ultracode", true), false);
  assert.equal(ultracodeCommand(" /Ultracode ON ", true), true);
  assert.equal(ultracodeCommand("/ultracode off", false), false);
  for (const msg of ["/ultracode plan the trip", "ultracode", "/ultracodes", ""]) {
    assert.equal(ultracodeCommand(msg, false), null);
  }
  assert.equal(ultracodeText("/ultracode plan\nthe trip"), "plan\nthe trip");
  assert.equal(ultracodeText("ultracode: plan the trip"), "ultracode: plan the trip");
});

test("the reviews of an answer left something to look at, or did not", () => {
  assert.equal(reviewState({ readers: 3 }), "done");
  assert.equal(reviewState({ readers: 3, open: [] }), "done");
  assert.equal(reviewState({ readers: 4, open: ["no date"] }), "open");
  assert.equal(reviewState({ readers: 8, late: true }), "late");
  assert.equal(reviewState({ readers: 0, missed: true }), "missed");
});
