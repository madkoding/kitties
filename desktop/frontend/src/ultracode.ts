import type { Reader, Session, Turn } from "./api";

// ULTRACODE: MORE EYES ON A TASK. A chat with it on has its kitties share each task and their
// answers reviewed before they are given, for many more tokens. The gateway does the work
// (internal/chat/ultracode.go); here it is turned on and off, and what the reviews found shows.

// takesUltracode says a chat may have it: only the person's own chats, not one where others write,
// a scheduled task's or the thread between two kitties.
export function takesUltracode(s: Session): boolean {
  return !s.exposed && !s.goal && !s.owner && !s.depth;
}

// ultracodeCommand reads "/ultracode", "/ultracode on" and "/ultracode off": what ultracode becomes
// from what it is now, or null when the text is a message like any other.
export function ultracodeCommand(text: string, on: boolean): boolean | null {
  const m = /^\/ultracode(?:\s+(on|off))?$/i.exec(text.trim());
  if (!m) {
    return null;
  }
  return m[1] ? m[1].toLowerCase() === "on" : !on;
}

// ultracodeText is the message as the chat keeps it: "/ultracode <task>" is stored without the
// command.
export function ultracodeText(text: string): string {
  return /^\s*\/ultracode\s+(\S[\s\S]*)$/i.exec(text)?.[1] ?? text;
}

type Review = NonNullable<Turn["review"]>;

// reviewState says how the reviews of an answer went: nothing left to look at (done), findings left
// as they were (open), changes nobody read again (late), or no review at all (missed).
export function reviewState(r: Review): "done" | "open" | "late" | "missed" {
  if (r.missed) {
    return "missed";
  }
  if (r.open?.length) {
    return "open";
  }
  return r.late ? "late" : "done";
}

// reviewsOf is the readers of an answer, review by review.
export function reviewsOf(log: Reader[]): Reader[][] {
  const out: Reader[][] = [];
  for (const r of log) {
    (out[r.round - 1] ??= []).push(r);
  }
  return out.filter(Boolean);
}

// reviewStage says what a chat with readers waits for: the readers, the one that refutes what they
// found, or the kitty, which has what stands to look at. "" is none of them.
export function reviewStage(readers: Reader[]): "readers" | "refuting" | "fixing" | "" {
  const now = reviewsOf(readers).pop() ?? [];
  const busy = now.filter((r) => r.state === "waiting" || r.state === "reading");
  if (busy.length > 0) {
    return busy.some((r) => r.looks === "refute") ? "refuting" : "readers";
  }
  return now.some((r) => r.found?.some((f) => f.verdict === "stands")) ? "fixing" : "";
}

// outcomeOf is what became of a finding: "open" is one that stood in the last review and the kitty
// left as it was, "back" one that was sent to it to fix.
export function outcomeOf(
  verdict: string | undefined,
  round: number,
  review?: Review,
): "open" | "back" | "fell" | "left" | "" {
  if (verdict !== "stands") {
    return verdict === "fell" || verdict === "left" ? verdict : "";
  }
  const last = Math.max(0, ...(review?.log ?? []).map((r) => r.round));
  return review?.open?.length && round === last ? "open" : "back";
}

// span is a stretch of time as the panel shows it: 0.7s, 42s, 3m 05s.
export function span(ms: number): string {
  if (ms < 9950) {
    return `${(Math.max(0, ms) / 1000).toFixed(1)}s`;
  }
  const s = Math.round(ms / 1000);
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${String(s % 60).padStart(2, "0")}s`;
}

// shortCount is a number of tokens the way a person reads one: 950, 48.2k, 1.3M.
export function shortCount(n: number): string {
  if (n < 1000) {
    return String(n);
  }
  return n < 1e6 ? `${(n / 1000).toFixed(1)}k` : `${(n / 1e6).toFixed(1)}M`;
}
