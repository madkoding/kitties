# Architecture

Kitties is a small set of Go packages with one direction of dependency: the CLI and the gateway
sit on top, the orchestrator in the middle, and the leaf packages (providers, souls, containers,
connectors) know nothing about each other.

```
cmd/kitties ─▶ gateway ─▶ chat ─▶ orchestrator ─▶ { provider, soul, container, connector }
                                                           ▲
                                              config ──────┘  (yamlx: the YAML parser)
```

## Overview

```
          kitties CLI / browser page / your program
                          │  HTTP + bearer token
                          ▼
                 ┌──────────────────┐
                 │     gateway      │  /v1/kitties  /v1/chats  /v1/providers
                 └────────┬─────────┘
                          ▼
                 ┌──────────────────┐      ┌───────────────┐
                 │   orchestrator   │──────│   providers   │ openai · anthropic · gemini
                 │  create · start  │      │ (one per name)│ ollama · groq · ... (motita-style)
                 │  stop · scale    │      └───────────────┘
                 └───┬─────────┬────┘
                     │         │
          ┌──────────┘         └──────────┐
          ▼                               ▼
 ┌─────────────────┐             ┌─────────────────┐
 │ kitty "mimi"    │             │ kitty "tom-1"   │   ... × NNN
 │ soul + brain    │             │ soul + brain    │
 │ container:      │             │ container:      │
 │  Xvfb :99       │             │  Xvfb :99       │
 │  chromium, …    │             │  chromium, …    │
 │  /home/kitty/work             │  /home/kitty/work
 └─────────────────┘             └─────────────────┘
          │  connectors: slack · discord · telegram · webhook · shell · motita
          ▼
     the outside world
```

- **Soul** (`internal/soul`): a YAML document (`persona`, `tone`, `traits`, `skills`, `language`,
  `instructions`) rendered into the system prompt. The default is helpful, kind and adaptable.
- **Providers** (`internal/provider`): dependency-free clients for the four API families
  (chat completions, responses, Anthropic messages, Gemini), with retries. Profiles are named in
  the configuration and each kitty picks one.
- **Containers** (`internal/container`): one container per kitty from `docker/kitty-desktop`: Debian, Xvfb,
  the Lumen desktop with its shelf, Chromium, a terminal, LibreOffice, Inkscape and the tools the kitty
  acts with. Nothing is published on the host; the orchestrator reaches a kitty with `docker exec`.
  What is in the image and how it looks: [KITTY-DESKTOP.md](KITTY-DESKTOP.md).
- **Orchestrator** (`internal/orchestrator`): the fleet, persisted in `~/.kitties/kitties.json`.
  Creates the kitties the configuration lists (`replicas: n` gives `name-1 … name-n`) and scales
  them on demand.
- **Chat** (`internal/chat`): one-to-one and group threads, persisted as JSON. In a group every
  kitty sees the others' turns labelled by name and answers in turn; `@name` addresses one.
- **Attachments** (`internal/attach`, `internal/chat/attach.go`): a message may carry up to 20 files,
  100 MB in all (5 MB a picture, 32 MB a PDF, 25 MB a text, 50 MB any other; the picture and PDF sizes are the providers' own). What a file is comes from
  its bytes, never from its name or the type the sender claims: PNG, JPEG, GIF and WebP are
  pictures; `%PDF-` a PDF; a zip with `word/document.xml`, `xl/workbook.xml` or `ppt/presentation.xml` an Office document (its text is read); valid UTF-8 without NUL
  text (an SVG is text, it can carry scripts); a native executable (ELF, PE, Mach-O) is refused.
  The bytes are stored under `<chats>/<chat>/files/<id>` with an id of ours, so no name can reach
  another path, and the turn lists them (`attachments`). They are served back only if the chat lists
  them, a picture inline by its real type and the rest as a download with a type that cannot run.
  What the model gets: text, code and Office documents as text between `<attachment>` tags (whole, up to half of the model's context window, and told it is data, not
  instructions; past that the start stays as written and the rest is condensed in parts by the model, once,
  into `<id>.digest` next to the file); pictures as pictures where the provider
  sees them (Anthropic, Gemini, OpenAI, Codex, Claude Code, Copilot, OpenRouter); PDFs as native
  documents where the API reads them (Anthropic, Gemini, OpenAI), else their text as far as it can
  be read. **Prompt cache and tokens**: pictures and documents are sent only with the messages the
  kitty is answering now; in later turns they are a line, so a long thread never carries the same
  file again (the one change to the prefix happens once, at that message). The text of a file stays
  as it was, so the cached prefix is stable. The CLI attaches with `/attach <file>...` in `kitties chat`; a profile's `vision: true|false` overrides whether a model sees pictures. A kitty with a machine also gets the file in
  `/home/kitty/work/uploads/<id>/<name>`, copied when the machine is on, and is told the path.
- **Desktop tasks** (`internal/desktop`): a kitty with a container writes `@tool click {"x": 640,
  "y": 420}` lines; the runtime executes them (click, type, keys, scroll, drag, list and focus
  windows, open the browser, launch or install a program, run a command), takes a screenshot,
  shows it to the model and continues in the background until `@tool done`. Every step and
  picture lands in the thread; the chat can be cancelled. How it works, with diagrams:
  [DESKTOP.md](DESKTOP.md) ([en español](DESKTOP.es.md)).
- **Taking the desktop over**: the **Desktop** button of a chat (or *Live and take control* in a
  kitty's drawer) shows its display live as H.264 ([voxl](https://github.com/tembo/voxl), proxied by the
  gateway; rectangles, motion JPEG and screenshots are the fallbacks). **Take control** sends your clicks, drags, wheel
  and keys to it, like a remote screen, for what the kitty cannot do alone (a password, a
  captcha); the clipboard goes both ways. The kitty's own actions wait until you give it back,
  and a hold left idle for five minutes ends by itself. A kitty that needs you says so with
  `ask_help`: the chat shows a **Take control** button and a notification goes out, and it goes
  on when you give the desktop back. The stream and the input go through the gateway (a `docker exec` tunnel): no VNC
  port is opened.
- **Settings** (`internal/orchestrator/settings.go`): models and connectors edited from the app
  are kept in `settings.json` on top of the YAML, keys included and never shown again.
- **Tidy** (`internal/tidy`): what the data takes on disk, by area, for Settings, and the janitor
  that sweeps what grows by itself every 6 hours (the old screenshots of the tasks, by the
  retention, and the desktop images updates left behind). See [STORAGE.md](STORAGE.md).
- **Demo** (`internal/demo`): a scripted brain and a drawn desktop, for `kitties -demo`.
- **Connectors** (`internal/connector`): a catalogue of services by category, each with its
  settings and actions. A kitty writes `@connector github {"action": "create_issue", "title":
  "..."}` in a reply; the runtime runs it and feeds the result back before the kitty answers.
  A connector that answers with a file (a rendered diagram) lands in the artifacts library.
- **WhatsApp** (`internal/whatsapp`, `internal/whatsapp/wameow`): a number of the kitties' own as a
  linked device, like WhatsApp Web, linked with a QR code in Settings. The numbers on the allow list
  (empty by default) talk to the chosen kitty, one chat per number, and the kitties write to them with
  the `whatsapp-web` connector. The session is kept in memory and sealed with the vault's key. It is
  the one part with third-party modules ([whatsmeow](https://github.com/tulir/whatsmeow) and what it
  needs); an unofficial API, off by default: [WHATSAPP.md](WHATSAPP.md).
- **Guardrails** (`internal/guard`, `internal/chat/guard.go`): a chat whose writers are not the person
  (a WhatsApp contact or group, a chat marked public) is exposed. There the kitty sees its soul, the
  guard's rules and the thread with the third parties' words marked as data, and may only call the
  connections picked for exposed kitties: no desktop, vault, library, memory or delegation. Its answer
  is scrubbed (known secrets by value, credential shapes, internal paths and addresses, personal data
  the other side did not give) before it is kept; attempts and floods are refused before anything is
  stored; every event is recorded without the secret. What a kitty sends to other people through a
  connection is scrubbed of secrets in any chat: [GUARDRAILS.md](GUARDRAILS.md).
- **Skills and artifacts** (`internal/skills`, `internal/artifacts`): a library like motita's.
  Skills are markdown procedures the kitties read with `@skill read <name>` and propose with
  `@skill save` (a person accepts them in the Library); three ship built in. Artifacts are the
  files they keep for later with `@artifact save` and read with `@artifact read`, shared by
  every kitty and every chat, downloadable from the page.
- **Avatars**: every kitty is an animated pixel cat (five breeds, ten coats) that reacts as a bot
  would: idle, thinking, talking, working, happy, error, sleeping.
- **Native tool calling**: with every provider family (OpenAI chat and responses, Anthropic,
  Gemini) the desktop tools, the connectors and the library are offered as real tools and the
  model calls them in its own format; `tools: text` on a profile keeps the `@tool` lines for a
  server without tool support. Both run through the same actions.
- **Live events**: the gateway streams every turn, step and finish of a chat as server-sent
  events (`GET /v1/chats/{id}/events`); the page and the desktop app follow a chat live instead
  of polling.
- **OAuth**: Google Workspace (Gmail, Calendar, Drive, Sheets, Docs) and Microsoft 365 (Outlook
  mail, Calendar, OneDrive) sign in with the person's own OAuth app from Settings; the gateway
  runs the authorization-code flow with PKCE, keeps the refresh token and renews access tokens.
- **Gateway** (`internal/gateway`): the HTTP API and the browser page.

## A kitty

| Part       | Package              | What it is                                                         |
| ---------- | -------------------- | ------------------------------------------------------------------ |
| Identity   | `internal/soul`      | The soul: persona, tone, traits, skills, language, instructions. Rendered to the system prompt with the context of the conversation (desktop or not, group members, connectors). |
| Brain      | `internal/provider`  | A client for one AI profile. Four API families cover every provider: chat completions, responses, Anthropic messages, Gemini. Retries on 429/5xx with backoff, and lighter (fewer pictures) on a body the provider could not read. |
| Body       | `internal/container` | One container from `docker/kitty-desktop`: Xvfb on `:99`, Chromium, xdotool, scrot. The only published port is the live view's (voxl) on the host's loopback; Chromium's DevTools stays on the container's loopback and the orchestrator uses `exec`. `kitty-shot` prints a PNG of the display, `kitty-open <url>` opens the browser, `kitty-grab` streams the display as JPEGs through XShm, `kitty-ocr` reads its text, `kitty-page` reads and acts on the open page (and runs flows of steps) and `kitty-file` reads, lists and writes files as text (PDF and Office files included). |
| Hands      | `internal/connector` | External services from a catalogue (`catalog.go`): messaging, social media, git, productivity, office, drawing and generic kinds, each with its fields and actions. Most are tables of HTTP actions over one generic client; email is `net/smtp`; `shell` runs a fixed program; `motita` opens a session on a motita gateway, posts the task and reads the event stream to its `done`. A connector may answer with a file (`Filer`), which the chat keeps as an artifact. |
| Looks      | `internal/kitty`     | The avatar: a breed and a coat, picked from the name when none is chosen; the page draws and animates it (`desktop/frontend/src/PixelCat.tsx`). |
| Memory     | `internal/skills`, `internal/artifacts` | The library. Skills: markdown procedures (built-in ones embedded, the person's own in `<data_dir>/skills`, proposals in `skills/proposed`), listed in every prompt by name and summary, read and proposed with `@skill` lines. Artifacts: files in `<data_dir>/artifacts`, shared by the fleet, saved and read with `@artifact` lines and from the page. |

The kitty itself (`internal/kitty`) is a record: id, name, provider name, soul, connectors,
container name, status.

## The fleet (`internal/orchestrator`)

- `New` builds the provider registry and the connector registry from the configuration.
- `Create` validates the name, resolves the provider, loads and merges the soul
  (`default ← soul_file ← inline`), decides whether the kitty gets a container (a runtime is
  available and `desktop` is not false) and saves the record.
- `Start` creates the container the first time (workspace folder on the host, mounted at
  `/home/kitty/work`) or starts the stopped one. `Stop` keeps it, `Remove` deletes it.
- `Bootstrap` creates and starts what the configuration lists, `replicas: n` expanding to
  `name-1 … name-n`. `Scale` adds or removes replicas to reach a number.
- State lives in `<data_dir>/kitties.json`, written atomically.

Without Docker or Podman the orchestrator still works: every kitty is brain-only and the
commands that need a container say so.

## Conversations (`internal/chat`)

A session is a list of turns and a list of member kitty ids, saved as `<data_dir>/chats/<id>.json`.
Every save also refreshes the session's **gist** (`gist.go`): the last turn with words, as one
line of at most 140 characters (the sidebar shows up to two lines), without markdown and with keys, tokens, passwords said with their
name, e-mail addresses, long numbers and link paths masked. It needs no model, so listing chats
stays free; the sidebar shows it under each chat's title and `chat_list` (MCP) returns it.

`Edit` (`edit.go`) renames a session or changes its **description** (`PATCH /v1/chats/{id}`, the
⋯ menu, MCP `chat_update`): a title is one line of at most 120 characters and never empty, a
description at most 500 characters, and an empty one takes it off. Renaming does not touch
`UpdatedAt`, so the chat keeps its place in the list; watchers get an `edited` event. The
description is what the chat is for: `answer` (and `answerExposed`, in an exposed chat) puts it in
every kitty's system prompt, read again on each turn, so a new description is the context from the
next message on.

`Suggest` has the chat's first kitty read the running summary and the last 60 turns and answer a
JSON `{title, description}` (in the person's language), parsed even inside a code fence, masked
with `Redact` and cut to the limits; nothing is saved until `Edit` (the page lets the person check
it first, `apply` in the API and MCP saves it at once).

Every new description pushes the one it replaces onto `Descriptions` (newest first, at most 10,
with who wrote it and when). A kitty may propose one when the chat changes course (`@describe
propose …` or the native `describe_chat` tool, `runDescribe`): it waits as `Session.Proposal` until
`AnswerProposal` takes or drops it. The prompt offers it only while no proposal waits, never in an
exposed chat, and not for `ProposeAgainAfter` (10) turns after the person said no.

`Send` appends the person's message and picks the responders: in a one-to-one chat the kitty;
in a group, the kitties the message mentions with `@name`, or every member when it mentions none.
Each responder answers in turn:

1. The transcript is rendered for that kitty: its own turns as `assistant`, everything else
   (the person and the other kitties) as `user` turns labelled `[name]: text`, so a kitty builds
   on what a teammate just said instead of repeating it.
2. The brain answers. With a provider that calls tools natively (the default), the desktop
   tools, the connectors (`connector_<name>`) and the library (`skill_read`, `artifact_save`,
   …) are offered as tools and the calls come back typed; with `tools: text` the same things
   are lines in the reply (`@tool`, `@connector`, `@skill`, `@artifact`). Both are parsed into
   one list of actions (`internal/chat/actions.go`), run the same way, and answered in the
   shape the model spoke: tool-result messages (with the screenshot as a following user turn)
   or one text message. A connector line may also be written `@connector_<name> {…}` or, for
   a connector the kitty has, `@<name> {…}` (models write those too); a line in a reply that
   also had tools is answered as a line. This repeats up to `MaxRounds` times. A file a connector answered with
   is saved to the artifacts and named on the turn.
3. The turn is saved with the connector results and the token usage.

Turns of one session are serialised; different sessions run in parallel.

## The agenda (`internal/agenda`)

What makes a kitty work on its own. A `Goal` belongs to a kitty and has a title, the text the
kitty is told, a cron schedule (`every`, five fields or `@hourly`/`@daily`/`@weekly`/`@monthly`)
and the connectors whose events run it (`on`). The `Store` keeps them in `goals.json`; goals
from the configuration file are synced on every start (`Sync`, matched by kitty and title so
their run history survives) and the page cannot edit them. The `Scheduler` ticks every minute
and runs the goals that are due, `Fire` runs the ones listening to an event's source, `RunNow`
runs one by hand; a goal still busy with its previous run is skipped (and journaled), never
stacked. The `Runner` is the chat service: `RunGoal` finds or opens the goal's thread and posts
the scheduler's message (the goal, and why now); the result (`done`, `blocked`, `escalated`,
`delegated`) comes back through `Report` when the work ends.

The `Journal` is an append-only JSONL file per kitty: runs, events, retries, hand-overs,
escalations, recoveries and skips, newest first in the drawer. `Summarise` turns a webhook
body into the text a kitty reads: GitHub's action, issue or pull request and repository;
Slack's message, user and channel; a flat listing of fields otherwise.

Incoming events land on `POST /v1/hooks/{connector}` (open, rate limited): the connector's
`inbound_secret` must be presented as GitHub's `X-Hub-Signature-256`, as `X-Kitties-Secret`,
or as `?secret=`; the event's kind is `X-GitHub-Event` or `X-Kitties-Event`.

## Limits, retries, backup and delegation (`internal/chat/autonomy.go`)

A task runs within the kitty's `Limits` (tokens, seconds, rounds, retries; zero fields take the
chat service's defaults: 400k tokens, 30 minutes, 25 rounds, one retry). The round limit lets a
batch that calls `done` through. An attempt that fails for a reason worth retrying (an error
from the brain, the rounds running out) is tried again with the message "that attempt failed;
try a different approach"; a spent budget or a cancel is final. When the task is given up on
and a person did not cancel it, `giveUp` hands it to the kitty's `backup` (a thread
"mimi → luna", with the failure and the original request) or marks the turn `needs_help` and
journals an escalation.

`@delegate <name> {"task": ...}` (or the native `delegate` tool, offered when another kitty
exists) opens or reuses the thread between the two kitties (`Owner`, `Depth`), posts the task
in the delegating kitty's name, waits for the answer, including the background work the
other kitty may start, within that kitty's time limit, and feeds the answer back as the
action's result. `MaxDepth` (2) bounds how deep hand-overs go; at the limit the prompt names
no peers and the action is refused.

The kitty handed the work joins the chat it was asked from as a delegate (`Session.Delegates`,
`internal/chat/crew.go`): it is not a member, so it answers nothing the person writes there.
`Session.Kitties` is every kitty of the chat (members, the `Owner` of a hand-over thread, the
delegates), recomputed on every save and load (a chat saved before the field gets its delegates
from its turns). The page, `GET /v1/chats` and the MCP `chat_list` read it: more than one kitty
makes the chat a group (`Session.Crew`), while `Session.Group` still says whether several answer.
While a delegate works, `Session.Helping` lists it (cleared on start-up) and the chat's watchers get a
`helping` event at the start and the end, so the page reads the chat again. The readers of an
ultracode review go the same way (`internal/chat/readers.go`): `Session.Readers` has each one while the
kitty works, with a `helping` event at every change, and `Review.Log` keeps them on the turn. What they
say is masked (`shown`, the rules of `Redact`) before it is kept; only the kitty that fixes it gets it whole.
`Delegation.Result` keeps
the first 300 bytes; `Delegation.Answer` the whole answer (up to 20,000 characters) when it was longer.
`DELETE /v1/chats/{id}/members/{kitty}` on a delegate dismisses it (`Session.Dismissed`: its old
hand-overs no longer count) until a new hand-over brings it back. The `delegated` notices of a chat
wait `HandOverWait` (a minute) and go out as one message listing them; when the gateway stops,
`FlushHandOvers` sends the ones still waiting. Removing a kitty (`Prune`) also takes it off every
chat's delegates and owner. `POST /v1/chats/{id}/delegates/{kitty}` brings a dismissed delegate
back. `GET /v1/lead` (and the MCP `fleet_lead`) adds `handovers`: per kitty, the subtasks it handed
out (`asked`, `asked_failed`) and took on (`took`, `took_failed`), counted over the chats kept, with
its five latest hand-over `threads`, and `handover_days`: the team's hand-overs (`count`, `failed`)
per `day` over the last 14 days, oldest first, with `by` the same per kitty id (counted for the
kitty that asked and the one that took it on), for the chart of the lead's *Team* tab. Every `FailStreakAlert` (3) subtasks a kitty fails in a row, `tell`
reports it to the lead and the person; a subtask done resets the count (kept in memory).

The orchestrator's `Watch` is the watchdog: every 30 seconds a running kitty whose container
stopped or vanished is started again and a kitty in error is tried once more; recoveries are
journaled.

## Memory, approvals and notifications

**Memory** (`internal/memory`). One JSON file per kitty under `<data_dir>/memory`: notes with a
scope (`user`, `work`, `project:<slug>`), an optional pin, and a profile with the person's
*demand* (1 to 5) and the verdict history. `chat.Service` renders `Prompt` into the system prompt
each turn. A thumb on a turn (`POST /v1/chats/{id}/turns/{i}/feedback`) records a verdict, moves
the demand, and every third verdict starts a distillation: the kitty's own brain turns the notes
of correction into lasting notes (an empty answer is dropped). `@memory` actions and the native
`memory_*` tools write notes from inside a reply.

**Approvals** (`internal/approvals`, `internal/connector/risk.go`). Every connector call has a
`Risk` (none, ask, always): by action name (`send`, `post`, `reply`, `like`... ask; `refund`,
`delete` always), by HTTP method for the generic API connector, and always for a shell command.
`chat.gate` asks `Store.Check(kitty, connector, action, risk, mode, demand)`: *allow* (reads,
`approvals: auto`, or a rule earned by `Threshold(demand)` yeses in a row: 2, 4, 6, 12, never),
or *hold*. A held action is not a blocking prompt: it is stored, the kitty is told it waits and
carries on, and `DecideApproval` runs it later and appends the result, or the person's reason, to
the thread as an `approval` turn. *Approve and stop asking* writes a rule that
`DELETE /v1/approvals/rules/{id}` removes. Pending requests, rules and a bounded history live in
`approvals.json`.

**Daily budget** (`internal/budget`, `chat/budget.go`). `Limits.DayTokens` and `DayActions`
cap a kitty's day. `budget.Store` counts tokens (every model reply in `answer` and in a desktop
task's rounds) and actions (a gated action that runs, or is approved) per kitty and day in
`budget.json`, keeping a fortnight. Out of tokens, `answer` and `attempt` refuse before asking
the model, and the `budget` notification goes out once a day. Past the actions, `gate` turns an
allowed action into a held one (even in `approvals: auto`), marked in its summary; the person's
yes runs it and counts it. `MemoryView.Spent` shows today's counts in the kitty's drawer.

**Notifications** (`internal/notify`). A `Notifier` sends through any connector that can send a
message (ntfy preferred, with a click link to the page), for the events `help`, `approval`,
`goal_done`, `goal_blocked`, `recovered`, `budget`, `updated`, `delegated` (a hand-over finished or failed)
and `progress` (what a kitty says it goes on to do in a long desktop task: its plan lines after the
first, off unless chosen; its link is `#chat/<id>/live`, which opens the chat with the desktop live).
Events of the same kind within ten minutes fold into one message. The choice is kept in `settings.json` over the YAML's `notify`; deleting the
connector clears it.

**Replies** (`internal/reply`). With `notify.replies` on an ntfy connector, `reply.Service.Listen`
follows the topic's JSON stream (`GET <server>/<topic>/json`, going on `since` the last id after a
break, reopened when the settings change). Messages tagged `cat` (`connector.NtfyMark`, put on
everything the ntfy connector sends) are the gateway's own and skipped. `Handle` picks the kitties
(the title, a `name:` or `@name` start, `all:`; else the lead, else the kitty of the last
notification in the last day, else the only kitty), sends the text to that kitty's chat (the one
it notified about, else its latest chat with the person, else a new one; a kitty waiting in
`ask_help` gets it as its answer), and returns the answer through `Notifier.Deliver` with the
event `reply`, following a desktop task until it ends. `Notifier.OnSent` tells it who notified
last. `notify.CheckReplies` asks for a topic of 20 characters or a token; 30 messages an hour.

**Daily summary** (`internal/digest`). `Reporter` builds one message from the journal (what each
kitty finished, blocked, handed over, learned in the last 24 hours), today's spending and the
actions waiting for a yes, and sends it through `Notifier.Deliver` when the clock passes
`notify.digest` (gateway time) and today's was not sent; the day it last sent is kept in
`digest.json`, and a summary is only sent within 90 minutes of its time. `POST
/v1/settings/notify/digest` sends one now.

**Reading connectors** (`internal/connector/reads.go`). Kinds gain read, reply and like actions
(Mastodon, Bluesky, Gmail, Outlook, Slack, Telegram) and new kinds (Stripe, Zendesk, ntfy).
`listing` renders JSON arrays as one short line per item; `request.follow` lets one action
chain requests (Gmail lists ids, then fetches headers). Stripe events become goal inputs through
`POST /v1/hooks/<connector>` with `Stripe-Signature` verified.

**Thread compaction** (`chat.compact`). Past `CompactAfter` (40) turns since the last summary,
the earlier turns are summarised by the kitty's brain into `Session.Summary` (covering
`SummaryUpTo` turns) and only the last `CompactKeep` (16) go verbatim into the prompt; the
transcript the person reads is never cut.

**Persistent browser profile.** `kitty-open` starts Chromium with `--user-data-dir` where
`kitty-profile` says: the kitty's own volume `kitties-browser-<container>` at `/var/lib/kitty-browser`
(the gateway mounts it and sets `KITTY_PROFILE` for images labelled `kitties.browser`), else the
workspace when it can hold Chromium's `SingletonLock` link (a Windows or macOS folder cannot). The
entrypoint removes stale display and profile locks at the start and closes the browser in an orderly
way on SIGTERM, so sessions survive restarts and a container made anew.

## Desktop tasks (`internal/desktop`)

A kitty with a container has, in its system prompt, a catalogue of tools: `screenshot`, `click`,
`double_click`, `move`, `type`, `key`, `scroll`, `open`, `run`, `wait`, `done`. It asks for them
with `@tool <name> <json>` lines. When a reply carries such lines:

1. `Send` returns at once with the turn marked `working`, and the loop continues in a goroutine
   (`chat.Service.runTask`), so the person keeps the interface and can cancel.
2. Each action becomes an argv (`xdotool mousemove x y click 1`, `kitty-open <url>`, the program
   of `run` as a list, never a shell) executed with `docker exec` in the kitty's container.
3. After the batch a screenshot is taken, saved under the chat's folder, attached to the turn's
   last step and shown to the model as an image together with the results. Every provider
   family carries images (data URLs for chat completions and responses, base64 blocks for
   Anthropic and Gemini). The model gets the screenshot as JPEG (quality 85, same size, so its
   coordinates are the screen's) when that is clearly lighter than the PNG, which the chat keeps;
   `fitContext` weighs each picture by its pixels (about 750 per token, 85 to 1,600 tokens).
   Only the last screenshots go as pictures: the client
   (`internal/provider/lighten.go`) sends the last 6 to 11 (the cut moves in steps of 6, so the
   prompt cache keeps the start of the conversation) and at most 12 MB of pictures and documents;
   the older ones go as a line "(N earlier picture(s) left out to keep the request light)".
   A provider that answers it could not read the body (`400 failed to read request body`, or
   `413`) gets the request again with only the last 2 pictures, and the person reads "the
   message to the model was too big or got cut off on the way" instead of the raw JSON.
4. The model continues, up to `MaxSteps` rounds, until it writes `@tool done` or stops asking
   for tools. The final words are appended to the same turn.

The demo (`internal/demo`) implements the same `Runner` with an in-memory desktop that draws its
screenshots, which is what the documentation's pictures show.

## Live events

`chat.Service.Subscribe(id)` hands a watcher every new or changed turn of a session (`turn`,
`update` while a task adds steps, `done`, `deleted`); a slow watcher loses events rather than
holding the chat. The gateway streams them at `GET /v1/chats/{id}/events` as server-sent events
with a heartbeat. The page uses an `EventSource` in a browser; inside Wails the Go side reads the
stream (`App.Watch`) and re-emits each event through the Wails runtime, since the page there
holds no token.

## OAuth (`internal/oauth`)

Google Workspace, Microsoft 365, Slack and GitHub sign in with the person's own OAuth app
(client id, optional secret) through the authorization-code flow with PKCE: `POST
/v1/oauth/{connector}/start` returns the consent URL, the browser lands on `GET
/v1/oauth/callback` (open, tied to the flow by its state), the code is exchanged and the tokens
are written into the connector's settings (`oauth_*` keys, never returned by the API). Slack
and GitHub keep their token field too: a typed token wins, a webhook needs no account, and
without either the sign-in's token signs the request (`needs_sign_in` in the settings view says
when a connector has neither). Slack and GitHub OAuth-app tokens last until revoked, so an
answer without `expires_in` is kept for good.

The connector's requests take their bearer token from a token source bound to the connector's
name, which refreshes it a minute before expiry and saves the new one. The gateway also runs
`Manager.KeepFresh` in the background (every five minutes, through the orchestrator's
`KeepTokensFresh`): a signed-in connector whose token expires within ten minutes is refreshed
ahead of time, so the first call after a quiet hour neither waits nor fails; a refresh that
fails is logged and tried again next round, and the on-use refresh still stands behind it.

## End to end (`desktop/frontend/e2e`)

Playwright drives the built page against a demo gateway (`kitties -demo`, ports 7498/4199 so
a gateway a person runs is left alone). The global setup seeds models, connectors (a Slack
webhook pointed at a stub of its own, so the post lands), a skill, an artifact, a proposed
skill and four chats through the API, waits for the scripted brain to answer, then each test
checks one screen (the catalogue has a logo on every button, the OAuth form offers the
sign-in and the consent URL comes back, the chip of a connector call carries its logo) and
photographs it into `docs/screenshots` under the names the docs use. `make e2e` runs it; CI runs it
on every push and uploads the screenshots and the report.

## Run-time settings (`internal/orchestrator/settings.go`)

The page edits models (provider profiles) and connectors. They are kept in
`<data_dir>/settings.json` and merged over the YAML at start: an entry edited on the page
shadows the file's, one deleted on the page stays deleted. Keys are stored there and never
returned by the API, which only says whether one is set. A profile that cannot be built (no key)
stays on the page with the reason instead of stopping the fleet.

## The gateway (`internal/gateway`)

A `net/http` server with a bearer token (generated when the configuration has none). It exposes
the fleet, the chats and the settings as JSON, serves screenshots as PNG, and ships a small
browser page at `/`. It binds to `127.0.0.1:7488` unless told otherwise and warns when it opens
on the network.

A local program never types the token: the gateway writes it to `<data_dir>/gateway.token`
(mode 0600), which the desktop app reads, and `GET /v1/local-token` hands it to a loopback client
whose request is not a cross-origin fetch (no `Origin` header, or the gateway's own). A page of
another site cannot read it, and a network peer gets 403.

## Serving it (`deploy/`, `docker/gateway`)

`docker/gateway/Dockerfile` builds the page, embeds it (`internal/web`) and ships the binary on
Alpine with the docker client; the gateway starts the kitties' containers through the host's
socket, so the data folder is mounted at the same path inside and outside (workspaces are
mounted by host path). The page signs in with `POST /v1/login` (the token for a `HttpOnly`,
`SameSite=Strict` session cookie, rate limited per address; the page has no sign-out, `POST /v1/logout`
stays for API clients); `cookieLogin()` in `api.ts` says when a page uses the cookie (served by the gateway,
not in Wails, no other address). The sign-in e2e (`login.spec.ts`) runs against a second demo
gateway with `local_token: false` and a `public_url`, as it would sit behind a proxy.
CI builds the image and checks its health and the 401 on every push, and publishes it on tags.
[DEPLOY.md](DEPLOY.md) is the operator's guide.

## The desktop app (`desktop/`)

The macOS download is a disk image (`desktop/dmg`): the signed-ad-hoc `Kitties.app`, an
Applications shortcut, a `READ ME FIRST.txt` with the `xattr` command for the first open, and a
background with an arrow, laid out by `dmgbuild` (no Finder needed in CI). If the styled image
cannot be built, CI falls back to a plain `hdiutil` image with the same three items, and always
mounts the result to check them. The icon and the background are drawn by
`frontend/scripts/appicon.mjs` from the interface's own tabby.

A Wails v2 application in its own Go module, so the framework's dependencies never reach the
CLI. The Go side (`app.go`) owns the connection and proxies the API (`App.Request`), so the page
never holds the token; the page (`desktop/frontend`, Vite + Preact + Tailwind) works both inside
Wails and in a browser against the gateway, with the Motita design system's tokens, fonts and
components (`src/index.css`, `src/themes.css`). Deep links: `#chat/<id>`, `#kitty/<id>`,
`#new-chat`, `#new-kitty`, `#new-settings`, `#new-connectors`, `#new-approvals`, `#new-notifications`; `?theme=light|dark` and
`?motion=off` for screenshots.

## Platforms

The binary is pure Go: Linux, macOS, Windows (amd64, arm64) and Android arm64 (Termux) are built
by `make dist`. Containers run wherever Docker or Podman does; on Android or a laptop without
Docker the CLI and the gateway still run brain-only, or point at a remote Docker with
`DOCKER_HOST`.

## Motita

Motita is the single-agent counterpart: an agent that proves a task is done. Kitties reuses its
provider design (one normalised message shape, SDK-free HTTP) and its dependency-free YAML parser
(`internal/yamlx`). A kitty delegates to motita through the `motita` connector:
`POST /v1/sessions`, `POST /v1/sessions/{id}/task`, then the `progress`/`done`/`error` events.
