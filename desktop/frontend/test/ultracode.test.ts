import assert from "node:assert/strict";
import { test } from "node:test";
import type { Reader, Session } from "../src/api.ts";
import {
  outcomeOf,
  reviewsOf,
  reviewStage,
  reviewState,
  shortCount,
  span,
  takesUltracode,
  ultracodeCommand,
  ultracodeText,
} from "../src/ultracode.ts";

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

const reader = (round: number, looks: Reader["looks"], more: Partial<Reader> = {}): Reader => ({
  kitty: "ana",
  round,
  looks,
  state: "done",
  ...more,
});
const stood = { found: [{ text: "no date", verdict: "stands" as const }] };

test("the readers of an answer go review by review", () => {
  const log = [reader(1, "safety"), reader(1, "refute"), reader(2, "safety")];
  assert.deepEqual(
    reviewsOf(log).map((r) => r.map((x) => x.looks)),
    [["safety", "refute"], ["safety"]],
  );
  assert.deepEqual(reviewsOf([reader(2, "safety")]).length, 1);
  assert.deepEqual(reviewsOf([]), []);
});

test("the chat says what it waits for", () => {
  assert.equal(reviewStage([]), "");
  assert.equal(
    reviewStage([reader(1, "safety"), reader(1, "correctness", { state: "waiting" })]),
    "readers",
  );
  assert.equal(
    reviewStage([reader(1, "safety", stood), reader(1, "refute", { state: "reading" })]),
    "refuting",
  );
  assert.equal(reviewStage([reader(1, "safety", stood), reader(1, "refute")]), "fixing");
  assert.equal(reviewStage([reader(1, "safety", stood), reader(2, "safety")]), "");
});

test("a finding fell, went back to the kitty or was left open", () => {
  const log = [reader(1, "safety", stood), reader(2, "safety", stood)];
  const review = { readers: 4, open: ["no date"], log };
  assert.equal(outcomeOf("stands", 1, review), "back");
  assert.equal(outcomeOf("stands", 2, review), "open");
  assert.equal(outcomeOf("stands", 2, { readers: 4, late: true, log }), "back");
  assert.equal(outcomeOf("stands", 1), "back");
  assert.equal(outcomeOf("fell", 2, review), "fell");
  assert.equal(outcomeOf("left", 2, review), "left");
  assert.equal(outcomeOf(undefined, 1), "");
});

test("times and tokens read at a glance", () => {
  assert.deepEqual([-5, 700, 9949, 9960, 59400, 185000].map(span), [
    "0.0s",
    "0.7s",
    "9.9s",
    "10s",
    "59s",
    "3m 05s",
  ]);
  assert.deepEqual([950, 48200, 1300000].map(shortCount), ["950", "48.2k", "1.3M"]);
});
