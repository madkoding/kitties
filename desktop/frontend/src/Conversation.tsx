import { Fragment } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Calling, Kitty, Session, Step, Turn } from "./api";
import { api, shotData } from "./api";
import ArtifactReader, { Inlines, Markdown } from "./ArtifactReader";
import { stepArgs, stepSentence, when } from "./format";
import { actionLabel, plainError } from "./friendly";
import { gatewayText } from "./gatewayText";
import { t } from "./i18n";
import { splitQuote } from "./quote";
import ReadersPanel from "./Readers";
import { ReviewNote } from "./UltracodeSwitch";
import { reviewStage } from "./ultracode";
import { useAllSteps, useTechDetails } from "./prefs";
import PixelCat, { type Mood } from "./PixelCat";
import ConnectorLogo from "./ConnectorLogo";
import {
  IconCamera,
  IconCrown,
  IconHand,
  IconMonitor,
  IconStop,
  IconShield,
  IconThumbDown,
  IconThumbUp,
} from "./icons";
import { RULE_LABEL, ruleTarget } from "./Approvals";
import HelpModal from "./Help";
import { Sent } from "./Attachments";
import LiveDesktop from "./LiveDesktop";
import { ask } from "./Confirm";
import Delegations, { Helping } from "./Delegations";
import { FollowButton, useFollow } from "./follow";

// Text is a message: a kitty's answer is drawn as markdown (lists, tables, code); what the person
// wrote stays as they typed it.
function Text({
  text,
  onOpen,
  rich,
}: {
  text: string;
  onOpen?: (name: string) => void;
  rich?: boolean;
}) {
  return (
    <div class={rich ? "text text-md" : "text"}>
      {rich ? (
        <Markdown text={text} onOpen={onOpen} chat />
      ) : (
        <Inlines text={text} onOpen={onOpen} />
      )}
    </div>
  );
}

// Shot loads a screenshot (through the API inside Wails) and shows it as a thumbnail.
export function Shot({
  path,
  big,
  latest,
  onOpen,
}: {
  path: string;
  big?: boolean;
  // latest is the picture the desktop column keeps in view: as wide as the column.
  latest?: boolean;
  onOpen?: (src: string) => void;
}) {
  const [src, setSrc] = useState<string>("");
  // A new path (a refresh) keeps showing the picture it has until the next one is ready to
  // paint: the box never goes blank in between, and a refresh that fails leaves the last picture.
  useEffect(() => {
    let alive = true;
    shotData(path)
      .then(
        (s) =>
          new Promise<string>((done) => {
            const img = new Image();
            img.onload = img.onerror = () => done(s);
            img.src = s;
          }),
      )
      .then((s) => alive && setSrc(s))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [path]);
  if (!src) {
    return <div class={big ? "live-shot" : `shot-thumb ${latest ? "shot-latest" : ""}`} />;
  }
  if (big) {
    return <img class="live-shot" src={src} alt={t("The kitty's display")} />;
  }
  return (
    <button
      class={`plain shot-thumb ${latest ? "shot-latest" : ""}`}
      onClick={() => onOpen?.(src)}
      aria-label={t("Open the screenshot")}
    >
      <img src={src} alt="" class="w-full h-full object-cover" />
    </button>
  );
}

// ShotMini is a small picture with no button around it, for a row that is a button itself.
function ShotMini({ path }: { path: string }) {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let alive = true;
    shotData(path)
      .then((s) => alive && setSrc(s))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [path]);
  return src ? <img class="desk-taskthumb" src={src} alt="" /> : <span class="desk-taskthumb" />;
}

function StepRow({
  step,
  chat,
  onOpen,
  folded,
  hero,
}: {
  step: Step;
  chat: string;
  onOpen: (src: string) => void;
  // folded is a step whose screenshot is not the latest one: it stays shut until asked for.
  folded?: boolean;
  // hero is the step of the screenshot the desktop column shows big: its row does not repeat it.
  hero?: boolean;
}) {
  const tech = useTechDetails();
  const [open, setOpen] = useState(false);
  const cls = step.error ? "failed" : step.action === "done" ? "done" : "";
  // The step reads as a sentence; what it did exactly (coordinates, the command, the result) is
  // on hover, or written out with the technical details on.
  const args = stepArgs(step.action, step.args);
  const result = step.action !== "done" ? step.result?.split("\n")[0].slice(0, 120) : "";
  const detail = [step.action, args, result].filter(Boolean).join(" · ");
  return (
    <div class="step" title={detail}>
      <span class={`what ${cls}`} aria-hidden="true" />
      <span class="how">
        {stepSentence(step.action, step.args)}
        {tech && (
          <code class="tech" data-testid="step-detail">
            {" "}
            {detail}
          </code>
        )}
        {step.error && (
          <span class="text-[var(--c-red)]">
            {" "}
            — {t("it did not work: {error}", { error: tech ? step.error : plainError(step.error) })}
          </span>
        )}
      </span>
      {step.shot && folded && !hero && (
        <button
          class="plain shot-fold"
          aria-expanded={open}
          aria-label={open ? t("Hide the screenshot") : t("Show the screenshot")}
          title={open ? t("Hide the screenshot") : t("Show the screenshot")}
          onClick={() => setOpen(!open)}
        >
          <IconCamera size={13} />
        </button>
      )}
      {step.shot && !hero && (!folded || open) && (
        <div class="shot">
          <Shot path={`/v1/chats/${chat}/shots/${step.shot}`} onOpen={onOpen} />
        </div>
      )}
    </div>
  );
}

// The steps of a turn that has any, and the position of the step with its latest screenshot.
const hasSteps = (turn: Turn) => (turn.steps?.length ?? 0) > 0;
const lastShotIndex = (turn: Turn) => (turn.steps || []).map((s) => !!s.shot).lastIndexOf(true);

// A plan is what the kitty said it was about to do (a line of its own, not an action): the
// person follows a task by these, and the actions between two of them stay folded under a count.
const isPlan = (s: Step) => s.action === "plan";
const actionCount = (steps: Step[]) => steps.filter((s) => !isPlan(s)).length;
const actionsLabel = (n: number) => (n === 1 ? t("1 action") : t("{n} actions", { n }));
// The latest thing a task says it does: its last plan, or else its last action as a sentence.
function latestLine(steps: Step[]): string {
  const last = steps[steps.length - 1];
  const plan = [...steps].reverse().find(isPlan);
  return plan?.result || (last ? stepSentence(last.action, last.args) : "");
}

// A part of a task: the plan it starts with (none before the first one) and its actions, by
// their place in the turn's steps.
interface Part {
  plan?: Step;
  items: number[];
}
function partsOf(steps: Step[]): Part[] {
  const parts: Part[] = [];
  steps.forEach((s, i) => {
    if (isPlan(s)) {
      parts.push({ plan: s, items: [] });
    } else {
      if (parts.length === 0) {
        parts.push({ items: [] });
      }
      parts[parts.length - 1].items.push(i);
    }
  });
  return parts;
}

// StepParts is a task as the person follows it: each plan of the kitty as a line, and the actions
// it took for it folded under how many they were; a tap opens them, one by one.
function StepParts({
  steps,
  chat,
  onOpen,
  working,
  shot,
  hero,
}: {
  steps: Step[];
  chat: string;
  onOpen: (src: string) => void;
  working?: boolean;
  // shot is the step whose screenshot is the one that shows (the others stay shut); hero is
  // whether it is shown big elsewhere already (the desktop column), so its row does not repeat it.
  shot: number;
  hero?: boolean;
}) {
  const parts = partsOf(steps);
  return (
    <div class="trail" aria-label={t("steps")} data-testid="step-parts">
      {parts.map((part, n) => (
        <StepPart
          key={n}
          part={part}
          steps={steps}
          chat={chat}
          onOpen={onOpen}
          live={!!working && n === parts.length - 1}
          shot={shot}
          hero={hero}
        />
      ))}
    </div>
  );
}

// A task at work longer than this asks before it is stopped: much of it would have to run again.
const STOP_ASKS_AFTER = 5 * 60_000;

// StopTask stops the task at work in a chat, right where the person reads what it is doing; the
// chat's Continue picks it up again. A task that has gone on for a while asks first.
function StopTask({ chat, since }: { chat: string; since?: string }) {
  const [busy, setBusy] = useState(false);
  return (
    <button
      class="plain step-stop"
      disabled={busy}
      onClick={async () => {
        const ran = since ? Date.now() - new Date(since).getTime() : 0;
        if (
          ran > STOP_ASKS_AFTER &&
          !(await ask(
            t(
              "This task has been at work for {n} minutes. Stop it? Continue in the chat picks it up again.",
              { n: Math.round(ran / 60_000) },
            ),
            t("Stop"),
          ))
        ) {
          return;
        }
        setBusy(true);
        await api.cancel(chat).catch(() => undefined);
        setBusy(false);
      }}
      data-testid="step-stop"
      title={t("Stop this task")}
    >
      <IconStop size={11} /> {t("Stop")}
    </button>
  );
}

function StepPart({
  part,
  steps,
  chat,
  onOpen,
  live,
  shot,
  hero,
}: {
  part: Part;
  steps: Step[];
  chat: string;
  onOpen: (src: string) => void;
  live: boolean;
  shot: number;
  hero?: boolean;
}) {
  const all = useAllSteps();
  const [toggled, setOpen] = useState<boolean | null>(null);
  // The person's choice in the preferences, until they open or close this one by hand.
  const open = toggled ?? all;
  const last = part.items.length > 0 ? steps[part.items[part.items.length - 1]] : undefined;
  // A call for help is the one action that asks something of the person: it never folds away.
  const shown = open ? part.items : part.items.filter((i) => steps[i].action === "ask_help");
  return (
    <div class="step-part" data-testid="step-part">
      {part.plan && (
        <div class={`step-plan ${live ? "is-live" : ""}`} data-testid="step-plan">
          {live ? <span class="spinner" /> : <span class="what" aria-hidden="true" />}
          <span class="min-w-0 flex-1">{part.plan.result}</span>
          {live && <StopTask chat={chat} since={steps[0]?.at} />}
        </div>
      )}
      {part.items.length > 0 && (
        <button
          class="plain step-count"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          data-testid="steps-toggle"
          title={open ? t("Hide the steps") : t("Show the steps")}
        >
          <span aria-hidden="true">{open ? "▾" : "▸"}</span>
          <span>{actionsLabel(part.items.length)}</span>
          {!open && live && last && last.action !== "ask_help" && (
            <span class="steps-last">· {stepSentence(last.action, last.args)}</span>
          )}
        </button>
      )}
      {live && !part.plan && <StopTask chat={chat} since={steps[0]?.at} />}
      {shown.map((i) => (
        <StepRow
          key={i}
          step={steps[i]}
          chat={chat}
          onOpen={onOpen}
          folded={i !== shot}
          hero={!!hero && i === shot}
        />
      ))}
    </div>
  );
}

// Desk is the second column when a kitty works on its desktop: the steps of one task and the
// latest screenshot, big and fixed; the earlier ones stay folded so the column is not all pictures.
function Desk({
  turns,
  chat,
  kitties,
  picked,
  onPick,
  onOpen,
}: {
  turns: Turn[];
  chat: string;
  kitties: Map<string, Kitty>;
  picked: number | null;
  onPick: (i: number) => void;
  onOpen: (src: string) => void;
}) {
  const tasks = turns.map((turn, i) => (hasSteps(turn) ? i : -1)).filter((i) => i >= 0);
  const index = picked !== null && tasks.includes(picked) ? picked : tasks[tasks.length - 1];
  const turn = turns[index];
  const steps = turn.steps || [];
  // The steps with a screenshot: the big picture is the latest unless the person walked back
  // (with the arrows, or ← and →); a new picture brings it forward again.
  const withShot = steps.map((st, i) => (st.shot ? i : -1)).filter((i) => i >= 0);
  const [back, setBack] = useState<number | null>(null);
  useEffect(() => setBack(null), [index, withShot.length]);
  const at =
    back !== null && withShot.includes(back) ? back : (withShot[withShot.length - 1] ?? -1);
  const shot = at;
  const walk = (by: number) => {
    const n = withShot.indexOf(at) + by;
    if (n >= 0 && n < withShot.length) {
      setBack(withShot[n]);
    }
  };
  const list = useRef<HTMLElement>(null);
  // A task that goes on keeps its newest line in view, unless the person scrolled up to read.
  const follow = useFollow(list, `${chat}:${index}`);
  const [listOpen, setListOpen] = useState(false);
  const who = (i: number) =>
    (turns[i].kitty && kitties.get(turns[i].kitty!)?.name) || turns[i].from;
  // A task is named by what the person asked (the turn before it), not by the kitty, which is
  // the same on every row; the position goes first on the bar.
  const lastShot = (i: number) => (turns[i].steps || []).filter((st) => st.shot).pop()?.shot;
  const taskLabel = (i: number, position = true) => {
    const ask = turns
      .slice(0, i)
      .reverse()
      .find((x) => x.from === "user")
      ?.text.replace(/\s+/g, " ")
      .trim();
    const name = ask ? (ask.length > 48 ? `${ask.slice(0, 47)}…` : ask) : who(i);
    return position ? `${tasks.indexOf(i) + 1}/${tasks.length} · ${name}` : name;
  };
  return (
    <aside
      class="conv-desk"
      ref={list}
      aria-label={t("Desktop")}
      data-testid="desk"
      onKeyDown={(e) => {
        const tag = (e.target as HTMLElement).tagName;
        if (tag === "INPUT" || tag === "TEXTAREA" || e.altKey || e.ctrlKey || e.metaKey) {
          return;
        }
        if (e.key === "ArrowLeft") {
          walk(-1);
        } else if (e.key === "ArrowRight") {
          walk(1);
        }
      }}
    >
      <header class="desk-head">
        <IconMonitor size={14} />
        <span class="flex-1">{t("Desktop")}</span>
        {turn.working && <span class="spinner" aria-label={t("working on its computer…")} />}
      </header>
      {tasks.length > 1 && (
        <div class="desk-tasks" data-testid="desk-tasks">
          <div class="desk-taskbar">
            <button
              class="plain"
              aria-label={t("Previous task")}
              disabled={tasks.indexOf(index) === 0}
              onClick={() => onPick(tasks[tasks.indexOf(index) - 1])}
            >
              ‹
            </button>
            <span class="desk-tasklabel" title={taskLabel(index)}>
              {taskLabel(index)}
            </span>
            <button
              class="plain"
              aria-label={t("Next task")}
              disabled={tasks.indexOf(index) === tasks.length - 1}
              onClick={() => onPick(tasks[tasks.indexOf(index) + 1])}
            >
              ›
            </button>
            <button
              class="plain desk-taskcount"
              aria-expanded={listOpen}
              data-testid="desk-tasks-toggle"
              onClick={() => setListOpen(!listOpen)}
            >
              {t("{n} tasks", { n: tasks.length })}
            </button>
          </div>
          {listOpen && (
            <div class="desk-tasklist" role="tablist" aria-label={t("Tasks")}>
              {tasks.map((i, n) => (
                <button
                  key={i}
                  role="tab"
                  aria-selected={i === index}
                  class={`plain desk-task ${i === index ? "on" : ""}`}
                  onClick={() => {
                    onPick(i);
                    setListOpen(false);
                  }}
                >
                  {lastShot(i) && <ShotMini path={`/v1/chats/${chat}/shots/${lastShot(i)}`} />}
                  <span class="desk-tasktext">
                    {n + 1} · {taskLabel(i, false)}
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>
      )}
      {shot >= 0 && (
        <div
          class="desk-hero"
          data-testid="desk-latest"
          tabIndex={0}
          aria-label={t("Screenshots: use the left and right arrow keys")}
        >
          <Shot latest path={`/v1/chats/${chat}/shots/${steps[shot].shot}`} onOpen={onOpen} />
          {withShot.length > 1 && (
            <div class="desk-walk" data-testid="desk-walk">
              <button
                class="plain"
                aria-label={t("Previous screenshot")}
                disabled={withShot.indexOf(at) === 0}
                onClick={() => walk(-1)}
              >
                ‹
              </button>
              <span>
                {withShot.indexOf(at) + 1} / {withShot.length}
              </span>
              <button
                class="plain"
                aria-label={t("Next screenshot")}
                disabled={withShot.indexOf(at) === withShot.length - 1}
                onClick={() => walk(1)}
              >
                ›
              </button>
            </div>
          )}
        </div>
      )}
      <StepParts
        key={`${chat}:${index}`}
        steps={steps}
        chat={chat}
        onOpen={onOpen}
        working={turn.working}
        shot={shot}
        hero
      />
      <FollowButton follow={follow} />
      {!turn.working && steps.filter((s) => s.shot).length > 1 && (
        <ReplayButtons chat={chat} index={index} onOpen={onOpen} />
      )}
    </aside>
  );
}

function isSafeReplaySrc(src: string): boolean {
  if (src.startsWith("data:image/")) {
    return true;
  }
  try {
    const u = new URL(src, location.href);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

// ReplayButtons make a task's screenshots into an animated GIF the person can watch and keep.
function ReplayButtons({
  chat,
  index,
  onOpen,
}: {
  chat: string;
  index: number;
  onOpen: (src: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const film = async (what: "watch" | "save") => {
    setBusy(true);
    setErr("");
    try {
      const src = await shotData(`/v1/chats/${chat}/turns/${index}/replay.gif`, "image/gif");
      if (!isSafeReplaySrc(src)) {
        throw new Error("unsafe replay source");
      }
      if (what === "watch") {
        onOpen(src);
      } else {
        const a = document.createElement("a");
        a.href = src;
        a.download = "kitty-task.gif";
        a.click();
      }
    } catch {
      setErr(t("The film could not be made."));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div class="flex items-center gap-2 mt-2" data-testid="replay">
      <button class="btn-ghost px-2 py-1 text-xs" disabled={busy} onClick={() => film("watch")}>
        ▶ {t("Watch it as a GIF")}
      </button>
      <button class="btn-ghost px-2 py-1 text-xs" disabled={busy} onClick={() => film("save")}>
        {t("Save the GIF")}
      </button>
      {err && <span class="text-xs text-[var(--c-red)]">{err}</span>}
    </div>
  );
}

function turnMood(turn: Turn, latest: boolean): Mood {
  if (turn.working) {
    return "working";
  }
  if (turn.text.includes("could not answer") || turn.text.includes("could not finish")) {
    return "error";
  }
  if (turn.steps?.some((s) => s.action === "done")) {
    return latest ? "happy" : "idle";
  }
  return latest ? "talking" : "idle";
}

// LimitNote shows a limit the kitty set on itself because the person asked, with a way to take
// it back: undoing puts back the mode there was before (none, for a new limit).
function LimitNote({
  kitty,
  limit,
}: {
  kitty: string;
  limit: { connector: string; action: string; mode: string; previous?: string };
}) {
  const [state, setState] = useState<"" | "busy" | "undone">("");
  const [err, setErr] = useState("");
  const target = ruleTarget(limit);
  const undo = async () => {
    setState("busy");
    setErr("");
    try {
      const action = limit.action === "*" ? "" : limit.action;
      await api.setRule(
        kitty,
        limit.connector,
        action,
        (limit.previous || "") as "ask" | "never" | "",
      );
      setState("undone");
    } catch (e) {
      setErr((e as Error).message);
      setState("");
    }
  };
  return (
    <div class="limit-note" data-testid="limit-note">
      <IconShield size={13} />
      <span class="flex-1">
        {limit.mode
          ? t("Limit set: {target} · {mode}", {
              target,
              mode: RULE_LABEL[limit.mode] || limit.mode,
            })
          : t("Limit lifted: {target}", { target })}
        {state === "undone" && <span class="text-[var(--t3)]"> · {t("undone")}</span>}
        {err && <span class="text-[var(--c-red)]"> · {err}</span>}
      </span>
      {state !== "undone" && (
        <button
          class="btn-ghost px-2 py-1 text-xs"
          disabled={state === "busy"}
          onClick={undo}
          data-testid="limit-undo"
        >
          {t("Undo")}
        </button>
      )}
    </div>
  );
}

// Feedback is the thumbs under what a kitty said: up is kept, down asks for a word on why. They
// teach the kitty what the person likes and how demanding they are.
function Feedback({ chat, index, current }: { chat: string; index: number; current: string }) {
  const [rating, setRating] = useState(current);
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState("");
  const [err, setErr] = useState("");
  useEffect(() => setRating(current), [current]);
  const send = async (r: "up" | "down" | "", n = "") => {
    setErr("");
    try {
      await api.feedback(chat, index, r, n);
      setRating(r);
      setAsking(false);
      setNote("");
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  return (
    <span class="feedback" data-testid="feedback">
      <button
        class={`plain fb ${rating === "up" ? "on up" : ""}`}
        aria-label={t("Good answer")}
        aria-pressed={rating === "up"}
        onClick={() => send(rating === "up" ? "" : "up")}
      >
        <IconThumbUp size={13} />
      </button>
      <button
        class={`plain fb ${rating === "down" ? "on down" : ""}`}
        aria-label={t("Not good")}
        aria-pressed={rating === "down"}
        onClick={() => (rating === "down" ? send("") : setAsking(true))}
      >
        <IconThumbDown size={13} />
      </button>
      {asking && (
        <span class="feedback-ask">
          <input
            value={note}
            aria-label={t("What was wrong")}
            placeholder={t("what was wrong? (it learns from this)")}
            onInput={(e) => setNote((e.target as HTMLInputElement).value)}
            onKeyDown={(e) => e.key === "Enter" && send("down", note.trim())}
          />
          <button class="btn-ghost px-2 py-0.5 text-xs" onClick={() => send("down", note.trim())}>
            {t("send")}
          </button>
        </span>
      )}
      {err && <span class="text-[var(--c-red)] text-xs">{err}</span>}
    </span>
  );
}

type Call = NonNullable<Turn["calls"]>[number];

// CallCard is one connector call of a turn: the service, what was asked and how it went, with
// what it answered folded under it.
function CallCard({ call, tech }: { call: Call; tech: boolean }) {
  const failed = !!call.error;
  const body = failed
    ? tech
      ? call.error
      : plainError(call.error || "")
    : call.output || t("done");
  return (
    <details class={`call-card${failed ? " failed" : ""}`} data-testid="call-card">
      <summary>
        <span class={`tag tag-logo ${failed ? "tag-red" : "tag-accent"}`}>
          {call.kind && <ConnectorLogo kind={call.kind} size={12} mono />}
          {call.name}
        </span>
        {call.action && <span class="call-action">{call.action}</span>}
        {call.detail && <code class="call-detail">{call.detail}</code>}
        <span class="call-state">{failed ? t("it did not work") : t("done")}</span>
      </summary>
      <pre class="call-output" data-testid="call-output">
        {body}
      </pre>
    </details>
  );
}

// CallingLine is a connector call running now: "calling jira… GET /rest/…".
function CallingLine({ call }: { call: Calling }) {
  return (
    <span class="working-line calling-line !mt-0" data-testid="calling">
      <span class="spinner" />
      {call.kind && <ConnectorLogo kind={call.kind} size={12} mono />}
      {t("{kitty} is calling {connector}…", { kitty: call.kitty, connector: call.connector })}
      {call.detail && <code class="call-detail">{call.detail}</code>}
    </span>
  );
}

// StepsFold is the steps of a turn under its message, for where there is no desktop column (the
// chat beside a live desktop, which already is the picture): the plans as lines, the actions
// folded under their count.
function StepsFold({
  steps,
  chat,
  working,
  onOpen,
}: {
  steps: Step[];
  chat: string;
  working?: boolean;
  onOpen: (src: string) => void;
}) {
  return (
    <div class="steps-fold" data-testid="steps-fold">
      <StepParts
        steps={steps}
        chat={chat}
        onOpen={onOpen}
        working={working}
        shot={lastShotIndex({ steps } as Turn)}
      />
    </div>
  );
}

// ThinkingLine says what the chat waits for before the answer: the readers of an ultracode review,
// the one that refutes, the kitty with what they found, or the kitty thinking.
function ThinkingLine({ session }: { session: Session }) {
  const n = session.reviewing ?? 0;
  const stage = reviewStage(session.readers ?? []);
  if (stage === "refuting") {
    return (
      <span data-testid="reviewing">
        {t("Another reader is trying to refute what they found…")}
      </span>
    );
  }
  if (n > 0) {
    return (
      <span data-testid="reviewing">
        {n === 1
          ? t("1 reader is reviewing the answer…")
          : t("{n} readers are reviewing the answer…", { n })}
      </span>
    );
  }
  return <>{stage === "fixing" ? t("going over what the readers found…") : t("thinking…")}</>;
}

function TurnCard({
  turn,
  index,
  chat,
  user,
  kitty,
  latest,
  onDesk,
  onOpen,
  onHelp,
  onContinue,
  onArtifact,
  fold,
}: {
  turn: Turn;
  index: number;
  chat: string;
  user: string;
  kitty?: Kitty;
  latest: boolean;
  // onDesk shows the steps of this turn in the desktop column.
  onDesk: (index: number) => void;
  // onOpen shows a picture of the message big.
  onOpen: (src: string) => void;
  // onHelp opens the kitty's desktop with the controls, when it asked for help.
  onHelp?: () => void;
  // onContinue has a task that stopped on its budget go on from where it was.
  onContinue?: () => void;
  // onArtifact reads an artifact of the library: the tags under the message, and the links in it.
  onArtifact?: (name: string) => void;
  // fold lists the steps right under the message, folded, instead of linking to the desktop column.
  fold?: boolean;
}) {
  const mine = turn.from === "user";
  // The scheduler's wake-up call and the answer to an approval read like the person's side,
  // without a cat.
  const scheduler = turn.from === "scheduler";
  const approval = turn.from === "approval";
  const system = scheduler || approval;
  const tech = useTechDetails();
  // A contact's reply on WhatsApp starts with the message it answers: "(replying to Ana …)".
  const [quote, body] = mine && turn.sender ? splitQuote(turn.text) : ["", turn.text];
  return (
    <div
      class={`msg ${mine || system ? "user" : "agent"} ${scheduler ? "scheduler" : ""} ${approval ? "approval-turn" : ""} ${turn.working ? "working" : ""} ${turn.needs_help ? "needs-help" : ""}`}
      // A WhatsApp contact's message says who wrote it, not the person's name.
      data-who={mine ? turn.sender || user : turn.from}
    >
      {!mine && !system && (
        <span class="msg-cat">
          <PixelCat
            breed={kitty?.avatar?.breed}
            color={kitty?.avatar?.color}
            mood={turn.needs_help ? "error" : turnMood(turn, latest)}
            size={40}
          />
        </span>
      )}
      {turn.needs_help && (
        <div class="help-line">
          <IconHand size={14} /> {t("{name} needs your help with this one.", { name: turn.from })}
        </div>
      )}
      {turn.asked_lead && !turn.needs_help && (
        <div class="help-line asked-lead" data-testid="asked-lead">
          <IconCrown size={14} />{" "}
          {t("{name} asked {lead}; the answer comes back here.", {
            name: turn.from,
            lead: turn.asked_lead,
          })}
        </div>
      )}
      {quote && (
        <div class="msg-quote" data-testid="msg-quote">
          {quote}
        </div>
      )}
      {turn.text && (
        <Text
          text={mine ? body : gatewayText(turn.text)}
          onOpen={onArtifact}
          rich={!mine && !system}
        />
      )}
      {turn.attachments && turn.attachments.length > 0 && (
        <Sent chat={chat} files={turn.attachments} onOpen={onOpen} />
      )}
      {turn.kitty &&
        turn.limits?.map((l, i) => <LimitNote key={i} kitty={turn.kitty!} limit={l} />)}
      {turn.review && !turn.working && (
        <ReviewNote review={turn.review} helped={turn.delegations} />
      )}
      {tech && turn.detail && (
        <pre class="tech-detail" data-testid="turn-detail">
          {turn.detail}
        </pre>
      )}
      {turn.steps && turn.steps.length > 0 && fold && (
        <StepsFold steps={turn.steps} chat={chat} working={turn.working} onOpen={onOpen} />
      )}
      {turn.steps && turn.steps.length > 0 && !fold && (
        <button
          class="plain desk-link"
          onClick={() => onDesk(index)}
          data-testid="desk-link"
          title={t("Show it on the desktop")}
        >
          <IconMonitor size={12} />
          {actionCount(turn.steps) === 1
            ? t("1 action on the desktop")
            : t("{n} actions on the desktop", { n: actionCount(turn.steps) })}
        </button>
      )}
      {turn.resumable && !turn.working && latest && onContinue && (
        <div class="callout flex items-center gap-2 mt-2" data-testid="resume-callout">
          <span class="flex-1">
            {t("{name} ran out of budget for this task; it can go on from where it was.", {
              name: kitty?.name || t("The kitty"),
            })}
          </span>
          <button class="btn-accent px-3 py-1.5 text-sm" onClick={onContinue} data-testid="resume">
            {t("Continue")}
          </button>
        </div>
      )}
      {turn.working && turn.steps?.[turn.steps.length - 1]?.action === "ask_help" && onHelp && (
        <div class="callout callout-warn flex items-center gap-2 mt-2" data-testid="help-callout">
          <span class="flex-1">
            {t("{name} is waiting for you on its desktop.", {
              name: kitty?.name || t("The kitty"),
            })}
          </span>
          <button
            class="btn-accent px-3 py-1.5 text-sm"
            onClick={onHelp}
            data-testid="help-take-control"
          >
            {t("Take control")}
          </button>
        </div>
      )}
      {turn.working && (
        <div class="working-line">
          <span class="spinner" /> {t("working on its computer…")}
        </div>
      )}
      {turn.calls && turn.calls.length > 0 && (
        <div class="call-cards">
          {turn.calls.map((c, i) => (
            <CallCard key={i} call={c} tech={tech} />
          ))}
        </div>
      )}
      {(turn.calls?.length || turn.usage?.input || turn.artifacts?.length || !mine) && (
        <div class="meta">
          <span
            title={
              turn.usage && (turn.usage.input || turn.usage.output)
                ? t("{input} → {output} tokens", {
                    input: turn.usage.input,
                    output: turn.usage.output,
                  })
                : undefined
            }
          >
            {when(turn.at)}
          </span>
          {tech && turn.usage && (turn.usage.input || turn.usage.output) ? (
            <span data-testid="tokens">
              {t("{input}→{output} tokens", { input: turn.usage.input, output: turn.usage.output })}
            </span>
          ) : null}
          {tech && turn.usage?.cache_read ? (
            <span
              data-testid="cache-hit"
              title={t("{read} read from cache, {write} written", {
                read: turn.usage.cache_read,
                write: turn.usage.cache_write ?? 0,
              })}
            >
              {t("{pct}% cached", {
                pct: Math.round((100 * turn.usage.cache_read) / Math.max(1, turn.usage.input)),
              })}
            </span>
          ) : null}
          {turn.looks && (turn.looks.shots || turn.looks.reads) ? (
            <span
              data-testid="looks"
              title={t(
                "About {shot} tokens in screenshots and {read} in text it read instead (estimates)",
                {
                  shot: turn.looks.shot_tokens ?? 0,
                  read: turn.looks.read_tokens ?? 0,
                },
              )}
            >
              {t("{shots} screenshots · {reads} read as text", {
                shots: turn.looks.shots ?? 0,
                reads: turn.looks.reads ?? 0,
              })}
            </span>
          ) : null}
          {turn.approvals?.map((a) => (
            <a key={a.id} class="tag tag-amber tag-logo" href="#new-approvals" title={a.summary}>
              <IconShield size={11} />{" "}
              {t("waiting for your yes: {action} ({connector})", {
                action: actionLabel(a.action),
                connector: a.connector,
              })}
            </a>
          ))}
          {turn.skills?.map((n) => (
            <span key={"s" + n} class="tag tag-amber">
              {t("skill · {name}", { name: n })}
            </span>
          ))}
          {turn.artifacts?.map((n) => (
            <button
              key={"a" + n}
              class="tag tag-green"
              data-testid="artifact-tag"
              onClick={() => onArtifact?.(n)}
            >
              ↓ {n}
            </button>
          ))}
          {!mine && !system && turn.kitty && !turn.working && (
            <Feedback chat={chat} index={index} current={turn.feedback || ""} />
          )}
        </div>
      )}
    </div>
  );
}

interface Props {
  session: Session | null;
  // onSend posts a message in the chat (the Continue button of a task stopped on its budget).
  onSend?: (text: string) => void;
  kitties: Kitty[];
  user: string;
  // pending is the message being sent, until the chat has it; waiting shows the kitties
  // thinking until one of them is at work.
  pending: string | null;
  waiting?: boolean;
  // sidebar is the chat beside a live desktop: one column (the desktop is the picture), the steps
  // folded under each message, and no second desktop opened from it.
  sidebar?: boolean;
}

export default function Conversation({
  session,
  kitties,
  user,
  pending,
  waiting,
  onSend,
  sidebar,
}: Props) {
  const byId = new Map(kitties.map((k) => [k.id, k]));
  const [zoom, setZoom] = useState<string>("");
  // reading is the artifact open in the reader.
  const [reading, setReading] = useState("");
  // helping is the kitty whose desktop is open because it asked for help.
  const [helping, setHelping] = useState<Kitty | null>(null);
  // The requests for help the person put off, by the step that asked: a new request opens again.
  const [later, setLater] = useState<Record<string, boolean>>({});
  // The chat follows what comes in while the person is at its end (beside a live desktop too, where
  // the kitty's latest line is what they want in view); scrolled up, it waits for them.
  const log = useRef<HTMLDivElement>(null);
  const follow = useFollow(log, session?.id);
  // With a task on a desktop the chat has two columns: what the kitty says, and what it does.
  // On a phone they are two tabs, and a strip under the chat keeps the latest picture in view.
  const [tab, setTab] = useState<"chat" | "desk">("chat");
  // picked is the task the person chose to look at; none follows the latest one.
  const [picked, setPicked] = useState<number | null>(null);
  const all = session?.turns || [];
  const tasks = all.map((turn, i) => (hasSteps(turn) ? i : -1)).filter((i) => i >= 0);
  const split = tasks.length > 0 && !sidebar;
  const lastTask = tasks[tasks.length - 1] ?? -1;
  // The width of the desktop column in a window, kept in this browser.
  const [deskW, setDeskW] = useState<number | null>(() => {
    try {
      return Number(localStorage.getItem("kitties.desk")) || null;
    } catch {
      return null;
    }
  });
  const conv = useRef<HTMLDivElement>(null);
  const resize = (w: number | null) => {
    const room = conv.current?.clientWidth ?? 1200;
    const next = w === null ? null : Math.round(Math.max(300, Math.min(w, 900, room * 0.7)));
    setDeskW(next);
    try {
      localStorage.setItem("kitties.desk", next ? String(next) : "");
    } catch {
      /* kept for this visit only */
    }
  };
  // On a phone, the answer is what the person wants when a task ends: the desktop tab gives the
  // chat back then.
  const running = lastTask >= 0 && !!all[lastTask]?.working;
  const wasRunning = useRef(false);
  useEffect(() => {
    if (wasRunning.current && !running) {
      setTab("chat");
    }
    wasRunning.current = running;
  }, [running]);
  useEffect(() => {
    setPicked(null);
    if (lastTask < 0) {
      setTab("chat");
    }
  }, [lastTask, session?.id]);
  // Escape closes a screenshot opened big, like a click on it does.
  useLayoutEffect(() => {
    if (!zoom) {
      return;
    }
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setZoom("");
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, [zoom]);
  // What the person sends takes them to the end, wherever they were.
  useEffect(() => {
    if (pending) {
      follow.toEnd();
    }
  }, [pending]);

  if (!session) {
    return (
      <main class="flex-1 flex items-center justify-center p-6">
        <div class="empty-card max-w-md p-6 text-center">
          <div class="text-3xl mb-2">🐱</div>
          <h2 class="font-mono text-lg mb-1">{t("No chat open")}</h2>
          <p class="text-sm text-[var(--t3)]">
            {t(
              "Pick a chat on the left, or start one with the kitties you want in it. In a group, write @name to pick who answers.",
            )}
          </p>
        </div>
      </main>
    );
  }
  const showDesk = (i: number) => {
    setPicked(i);
    setTab("desk");
  };
  const strip = split ? all[picked !== null && tasks.includes(picked) ? picked : lastTask] : null;
  const stripShot = strip ? lastShotIndex(strip) : -1;
  const stripStep = strip?.steps?.[strip.steps.length - 1];
  return (
    <div
      ref={conv}
      class={`conv ${split ? "conv-split" : ""} tab-${tab}`}
      style={deskW ? { "--desk-w": `${deskW}px` } : undefined}
    >
      {split && (
        <div class="conv-tabs" role="tablist">
          {(["chat", "desk"] as const).map((id) => (
            <button
              key={id}
              role="tab"
              class={`plain conv-tab ${tab === id ? "on" : ""}`}
              aria-selected={tab === id}
              data-testid={`tab-${id}`}
              onClick={() => setTab(id)}
            >
              {id === "chat" ? t("Chat") : t("Desktop")}
              {id === "desk" && strip?.working && <span class="spinner" />}
            </button>
          ))}
        </div>
      )}
      <div class="conv-chat">
        <div
          ref={log}
          class="flex-1 overflow-y-auto px-4 sm:px-8 py-5 flex flex-col gap-3 scroll-thin"
          role="log"
        >
          {(session.turns || []).length === 0 && !pending && (
            <div class="empty-card max-w-md mx-auto mt-10 p-5 text-center" data-testid="chat-empty">
              <div class="text-2xl mb-1">👋</div>
              <p class="text-sm text-[var(--t2)]">
                {session.members.length > 1
                  ? t(
                      "Say hello to the team, or give them a task. Write @name to pick who answers.",
                    )
                  : t("Say hello, ask a question, or give it a task to work on.")}
              </p>
            </div>
          )}
          {(session.turns || []).map((turn, i, all) => (
            <Fragment key={i}>
              <TurnCard
                key={i}
                turn={turn}
                index={i}
                chat={session.id}
                user={user}
                kitty={turn.kitty ? byId.get(turn.kitty) : undefined}
                latest={i >= all.length - session.members.length}
                onDesk={showDesk}
                onOpen={setZoom}
                onArtifact={setReading}
                fold={sidebar}
                onHelp={
                  sidebar
                    ? undefined
                    : () => {
                        const k = turn.kitty ? byId.get(turn.kitty) : undefined;
                        if (k) {
                          setHelping(k);
                        }
                      }
                }
                onContinue={
                  onSend
                    ? () => {
                        const k = turn.kitty ? byId.get(turn.kitty) : undefined;
                        const who = k && session.members.length > 1 ? `@${k.name} ` : "";
                        onSend(who + t("Continue where you left off."));
                      }
                    : undefined
                }
              />
              {turn.delegations && turn.delegations.length > 0 && (
                <Delegations
                  delegations={turn.delegations}
                  from={turn.from}
                  kitties={byId}
                  onOpen={setReading}
                />
              )}
            </Fragment>
          ))}
          {pending && (
            <div class="msg user" data-who={user}>
              <Text text={pending} />
            </div>
          )}
          {session.helping && session.helping.length > 0 && (
            <Helping helping={session.helping} kitties={byId} />
          )}
          {(pending ||
            waiting ||
            (session.calling?.length ?? 0) > 0 ||
            (session.reviewing ?? 0) > 0) && (
            <>
              <div class="flex items-end gap-2 px-2 mt-2" data-testid="thinking">
                {session.members.map((id) => {
                  const k = byId.get(id);
                  return k ? (
                    <PixelCat
                      key={id}
                      breed={k.avatar?.breed}
                      color={k.avatar?.color}
                      mood="thinking"
                      size={36}
                    />
                  ) : null;
                })}
                {session.calling && session.calling.length > 0 ? (
                  <span class="flex flex-col gap-1">
                    {session.calling.map((c, i) => (
                      <CallingLine key={i} call={c} />
                    ))}
                  </span>
                ) : (
                  <span class="working-line !mt-0">
                    <span class="spinner" /> <ThinkingLine session={session} />
                  </span>
                )}
              </div>
            </>
          )}
          {session.readers && session.readers.length > 0 && (
            <details class="readers-live" open data-testid="readers-live">
              <summary>{t("What each reader is doing")}</summary>
              <ReadersPanel readers={session.readers} />
            </details>
          )}
          <FollowButton follow={follow} />
          {session &&
            !helping &&
            !sidebar &&
            (session.turns || []).map((turn, i) => {
              const last = turn.steps?.[turn.steps.length - 1];
              const k = turn.kitty ? byId.get(turn.kitty) : undefined;
              const key = `${session.id}:${i}:${turn.steps?.length}`;
              return turn.working && last?.action === "ask_help" && k && !later[key] ? (
                <HelpModal
                  key={key}
                  kitty={k}
                  chat={session.id}
                  turn={i}
                  step={last}
                  onTakeControl={() => {
                    setLater({ ...later, [key]: true });
                    setHelping(k);
                  }}
                  onClose={() => setLater({ ...later, [key]: true })}
                />
              ) : null;
            })}
          {helping && <LiveDesktop kitty={helping} autoControl onClose={() => setHelping(null)} />}
        </div>
        {strip && stripStep && (
          <div class="desk-strip" data-testid="desk-strip">
            {stripShot >= 0 && (
              <Shot
                path={`/v1/chats/${session.id}/shots/${strip.steps![stripShot].shot}`}
                onOpen={setZoom}
              />
            )}
            <button class="plain desk-strip-text" onClick={() => setTab("desk")}>
              {strip.working && <span class="spinner" />}
              <span class="flex-1">{latestLine(strip.steps!)}</span>
              <IconMonitor size={14} />
            </button>
          </div>
        )}
      </div>
      {split && (
        <div
          class="conv-bar"
          role="separator"
          aria-orientation="vertical"
          aria-label={t("Resize the desktop column")}
          aria-valuenow={deskW ?? undefined}
          tabIndex={0}
          data-testid="desk-bar"
          title={t("Drag to resize; double-click to reset")}
          onDblClick={() => resize(null)}
          onPointerDown={(e) => (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)}
          onPointerMove={(e) => {
            if ((e.currentTarget as HTMLElement).hasPointerCapture(e.pointerId)) {
              const box = conv.current?.getBoundingClientRect();
              box && resize(box.right - e.clientX);
            }
          }}
          onKeyDown={(e) => {
            const now =
              deskW ??
              (conv.current?.querySelector(".conv-desk") as HTMLElement | null)?.offsetWidth ??
              450;
            if (e.key === "ArrowLeft") {
              resize(now + 24);
            } else if (e.key === "ArrowRight") {
              resize(now - 24);
            }
          }}
        />
      )}
      {split && (
        <Desk
          turns={all}
          chat={session.id}
          kitties={byId}
          picked={picked}
          onPick={setPicked}
          onOpen={setZoom}
        />
      )}
      {zoom && (
        <div
          class="fixed inset-0 z-40 bg-black/80 flex items-center justify-center p-6 backdrop"
          onClick={() => setZoom("")}
          data-testid="zoom"
        >
          <img
            src={zoom}
            alt={t("Screenshot")}
            class="max-w-full max-h-full border border-[var(--neon-cyan)] shadow-[var(--glow-cyan)]"
          />
        </div>
      )}
      {reading && <ArtifactReader name={reading} onClose={() => setReading("")} />}
    </div>
  );
}
