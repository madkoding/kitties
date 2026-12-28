import type { Session, Turn } from "./api";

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
