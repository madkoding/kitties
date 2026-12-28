import type { Delegation, Session, Turn } from "./api";
import { t } from "./i18n";
import { IconSparkles } from "./icons";
import ReadersPanel from "./Readers";
import { reviewState } from "./ultracode";

// The price is said wherever ultracode is turned on.
export const ultracodeCost = () =>
  t(
    "Ultracode is on in this chat: the kitties share each task, and other readers review the answer before you get it. It is slower and spends many more tokens.",
  );

// UltracodeSwitch turns ultracode on and off in a chat, from its header: a word when it is on.
export function UltracodeSwitch({
  session,
  onSwitch,
}: {
  session: Session;
  onSwitch: (on: boolean) => void;
}) {
  const on = !!session.ultracode;
  return (
    <button
      class={on ? "tag tag-accent flex items-center gap-1" : "btn-ghost p-2 text-[var(--t4)]"}
      onClick={() => onSwitch(!on)}
      title={
        on
          ? t("Turn ultracode off in this chat")
          : t(
              "Turn ultracode on in this chat: the work is shared and reviewed, for many more tokens",
            )
      }
      aria-label="ultracode"
      aria-pressed={on}
      data-testid="chat-ultracode"
    >
      <IconSparkles size={on ? 10 : 14} />
      {on && <span>ultracode</span>}
    </button>
  );
}

const REVIEW = {
  done: (n: number) => t("Reviewed by {n} readers", { n }),
  open: (n: number, open: number) =>
    open === 1
      ? t("Reviewed by {n} readers: 1 finding left open", { n })
      : t("Reviewed by {n} readers: {open} findings left open", { n, open }),
  late: (n: number) => t("Reviewed by {n} readers, but not again after its last changes", { n }),
  missed: () => t("Not reviewed: no reader could finish"),
};

// ReviewNote is how the reviews of an answer went (ultracode): one line, with what each reader did
// folded under it (an answer from before that was kept has only the findings left as they are).
export function ReviewNote({
  review,
  helped,
}: {
  review: NonNullable<Turn["review"]>;
  helped?: Delegation[];
}) {
  const state = reviewState(review);
  const head = (
    <>
      <IconSparkles size={13} />{" "}
      <span class="flex-1">{REVIEW[state](review.readers, review.open?.length ?? 0)}</span>
    </>
  );
  const cls = `limit-note${state === "done" ? "" : " review-warn"}`;
  const log = review.log ?? [];
  if (!review.open?.length && log.length === 0) {
    return (
      <div class={cls} data-testid="review-note">
        {head}
      </div>
    );
  }
  return (
    <details class="review-open" data-testid="review-note">
      <summary class={cls} title={t("Show what each reader did")}>
        {head}
      </summary>
      {log.length > 0 ? (
        <ReadersPanel readers={log} review={review} helped={helped} />
      ) : (
        <ul>
          {review.open!.map((f, i) => (
            <li key={i}>{f}</li>
          ))}
        </ul>
      )}
    </details>
  );
}
