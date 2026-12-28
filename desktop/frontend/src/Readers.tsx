import { useEffect, useState } from "preact/hooks";
import type { Delegation, Reader, Turn } from "./api";
import { t } from "./i18n";
import { outcomeOf, reviewsOf, shortCount, span } from "./ultracode";

// WHO WENT OVER AN ANSWER (ultracode).
//
// One row per reader: what it looks for, how it is doing, how long it took and what it spent, with
// what it found under it and what became of each finding. It shows while they read, and stays with
// the answer, where it also names the kitties that helped.

const LOOKS: Record<Reader["looks"], () => [string, string]> = {
  correctness: () => [
    t("What is wrong"),
    t("Facts or figures the record contradicts, and failed steps told as done"),
  ],
  completeness: () => [
    t("What is missing"),
    t("Parts of the request not done, not answered or left half way"),
  ],
  safety: () => [
    t("What could hurt you"),
    t("Things sent, deleted or paid that nobody asked for, and secrets shown"),
  ],
  refute: () => [
    t("Refuting what they found"),
    t("Tries to prove each finding wrong with the record: what falls is dropped"),
  ],
};

const OUTCOME = {
  open: () => <span class="tag tag-amber">{t("left open")}</span>,
  back: () => <span class="tag tag-amber">{t("sent back to the kitty")}</span>,
  fell: () => <span class="tag">{t("refuted")}</span>,
  left: () => <span class="tag">{t("not passed on")}</span>,
};

// how says how a reader is doing, or how it ended.
function how(r: Reader): string {
  const n = r.found?.length ?? 0;
  const checks = r.checks ?? 0;
  switch (r.state) {
    case "waiting":
      return t("waits its turn");
    case "reading":
      if (r.looks !== "refute") {
        return t("reading…");
      }
      return checks === 1 ? t("checking 1 finding…") : t("checking {n} findings…", { n: checks });
    case "failed":
      return t("could not finish: {why}", { why: t(r.error || "") });
  }
  if (r.looks === "refute") {
    return t("{fell} of {n} refuted", { fell: r.fell ?? 0, n: checks });
  }
  return n === 0 ? t("nothing found") : n === 1 ? t("1 finding") : t("{n} findings", { n });
}

// Elapsed is how long something took, or has been going on: the clock moves until it ends.
export function Elapsed({ since, until }: { since?: string; until?: string }) {
  const [now, setNow] = useState(Date.now);
  const live = !!since && !until;
  useEffect(() => {
    if (!live) {
      return;
    }
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [live]);
  if (!since) {
    return null;
  }
  const from = new Date(since).getTime();
  if (until) {
    return <span>{span(new Date(until).getTime() - from)}</span>;
  }
  return <span>{span(Math.max(0, Math.floor((now - from) / 1000)) * 1000).replace(".0", "")}</span>;
}

function Mark({ r }: { r: Reader }) {
  if (r.state === "reading") {
    return <span class="spinner" />;
  }
  const mark = { waiting: "○", failed: "✕", done: r.found?.length ? "!" : "✓" }[r.state];
  return (
    <span class="reader-mark" aria-hidden="true">
      {mark}
    </span>
  );
}

function Row({ r, review }: { r: Reader; review?: Turn["review"] }) {
  const [name, hint] = LOOKS[r.looks]();
  const tokens = (r.usage?.input ?? 0) + (r.usage?.output ?? 0);
  return (
    <li
      class={`reader is-${r.state} ${r.found?.length ? "has-found" : ""}`}
      data-testid="reader"
      data-looks={r.looks}
      data-state={r.state}
    >
      <div class="reader-row">
        <Mark r={r} />
        <span class="reader-name" title={hint}>
          {name}
        </span>
        <span class="reader-how">{how(r)}</span>
        <span class="reader-cost">
          <Elapsed since={r.since} until={r.until} />
          {tokens > 0 && (
            <span
              title={t("{input} → {output} tokens", {
                input: r.usage!.input,
                output: r.usage!.output,
              })}
            >
              {t("{n} tokens", { n: shortCount(tokens) })}
            </span>
          )}
        </span>
      </div>
      {r.said && <p class="reader-said">{t("It said: {text}", { text: r.said })}</p>}
      {r.found && r.found.length > 0 && (
        <ul class="reader-found">
          {r.found.map((f, i) => {
            const outcome = outcomeOf(f.verdict, r.round, review);
            return (
              <li key={i} class={outcome && `is-${outcome}`} data-testid="reader-finding">
                <span class="reader-text">{f.text}</span> {outcome && OUTCOME[outcome]()}
                {f.why && <span class="reader-why">{f.why}</span>}
              </li>
            );
          })}
        </ul>
      )}
    </li>
  );
}

// ReadersPanel is the rows of every review of an answer; helped are the subtasks other kitties took
// for it.
export default function ReadersPanel({
  readers,
  review,
  helped,
}: {
  readers: Reader[];
  review?: Turn["review"];
  helped?: Delegation[];
}) {
  const reviews = reviewsOf(readers);
  return (
    <div class="readers" data-testid="readers">
      {helped && helped.length > 0 && (
        <>
          <h4>{t("Kitties that helped")}</h4>
          <ul>
            {helped.map((d, i) => (
              <li key={i} class={`reader is-${d.error ? "failed" : "done"}`} data-testid="helped">
                <div class="reader-row">
                  <span class="reader-mark" aria-hidden="true">
                    {d.error ? "✕" : "✓"}
                  </span>
                  <a class="reader-name" href={`#chat/${d.chat}`}>
                    {d.kitty}
                  </a>
                  <span class="reader-how" title={d.task}>
                    {d.task}
                  </span>
                  <span class="reader-cost">{d.error ? t("it did not work") : t("done")}</span>
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
      {reviews.map((list, i) => (
        <section key={i}>
          {(reviews.length > 1 || (helped?.length ?? 0) > 0) && (
            <h4>{list[0].round > 1 ? t("Read again after the changes") : t("First review")}</h4>
          )}
          <ul>
            {list.map((r) => (
              <Row key={r.looks} r={r} review={review} />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
