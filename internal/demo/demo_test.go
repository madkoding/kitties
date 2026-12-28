package demo

import (
	"bufio"
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madkoding/kitties/internal/container"
	"github.com/madkoding/kitties/internal/kitty"
	"github.com/madkoding/kitties/internal/provider"
)

func ask(t *testing.T, b *Brain, system, user string) string {
	t.Helper()
	r, err := b.Complete(context.Background(), []provider.Message{{Role: "system", Content: system}, {Role: "user", Content: user}})
	if err != nil {
		t.Fatal(err)
	}
	return r.Content
}

func TestBrain(t *testing.T) {
	b := NewBrain()
	desk := "You are Mimi, a kitty.\n@tool done {}"
	if b.Describe() == "" {
		t.Error("Describe")
	}
	if got := ask(t, b, desk, "[Pat]: hello"); !strings.Contains(got, "I am Mimi") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[Pat]: open https://example.org please"); !strings.Contains(got, `@tool open {"url": "https://example.org"}`) {
		t.Error(got)
	}
	if got := ask(t, b, "You are Tom", "[Pat]: open the site"); strings.Contains(got, "@tool") {
		t.Error("no desktop, no tools: " + got)
	}
	if got := ask(t, b, "You review work another assistant did.", "THE REQUEST:\nopen the plan"); got != "NONE" {
		t.Error("a reader of ultracode has nothing to report: " + got)
	}
	if got := ask(t, b, "You review work another assistant did. Look ONLY for what is missing: go through it", "THE REQUEST:\nplan the launch"); !strings.HasPrefix(got, "FINDING: ") {
		t.Error("the reader of what is missing finds something in a plan: " + got)
	}
	if got := ask(t, b, "Reviewers reported the numbered findings below", "THE FINDINGS:\n1. no date"); !strings.HasPrefix(got, "1 FALLS") {
		t.Error("what it found falls: " + got)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	for _, look := range []string{"what is wrong: facts", "what could hurt the person"} {
		if got := review(stopped, "Look ONLY for "+look, "the launch plan"); got != "NONE" {
			t.Errorf("%s: %s", look, got)
		}
	}
	// With a connector listed, a request to post goes through it; the answer reads the result.
	withSlack := "You are Mimi, a kitty.\nYou can use these external services by writing a line of the form @connector <name> <json arguments> on its own; the result comes back to you as a message:\n- team-slack: posts to #launch\n- wiki: the team wiki\n"
	if got := ask(t, b, withSlack, "[Pat]: please post the announcement"); !strings.Contains(got, `@connector team-slack {"text":`) {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[Pat]: please post the announcement"); strings.Contains(got, "@connector") {
		t.Error("no connector listed: " + got)
	}
	if got := ask(t, b, withSlack, "Results of your actions:\n- @connector team-slack {\"text\": \"x\"}: ok\n  ok\n\nContinue, and answer the person."); !strings.Contains(got, "Posted!") {
		t.Error(got)
	}
	if got := ask(t, b, withSlack, "Results of your actions:\n- @connector team-slack {\"text\": \"x\"}: failed: boom\n\nContinue, and answer the person."); !strings.Contains(got, "refused") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "Results of your actions:\n- @skill read report-findings: ok\n  # Report\n- @artifact save {\"name\": \"launch-plan.md\"}: ok\n\nContinue, and answer the person."); !strings.Contains(got, "launch-plan.md") || strings.Contains(got, "@tool") {
		t.Error("library results end the turn: " + got)
	}
	peers := desk + "\nOther kitties you can hand a subtask to: luna, tom. Write @delegate <name> on its own line.\n"
	if got := ask(t, b, peers, "[Pat]: ask luna to summarise the plan"); !strings.Contains(got, `@delegate luna {"task": "summarise the plan"}`) {
		t.Error(got)
	}
	if got := ask(t, b, peers, "[Pat]: ask tom"); !strings.Contains(got, `@delegate tom {"task": "help with this"}`) {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[Pat]: ask luna to summarise"); strings.Contains(got, "@delegate") {
		t.Error("no peers, no delegation: " + got)
	}
	if got := ask(t, b, peers, "[Pat]: ask zed to do it"); strings.Contains(got, "@delegate") {
		t.Error("not a peer: " + got)
	}
	if got := ask(t, b, peers, "Results of your actions:\n- @delegate luna {\"task\": \"x\"}: ok\n  luna answered:\n  done\n\nContinue, and answer the person."); !strings.Contains(got, "luna took care of it") {
		t.Error(got)
	}
	// Memory: the kitty keeps what it is told, thanks for it, and consolidates the feedback it got.
	// Asked to hold back, it limits itself, and says so once it is set.
	if got := ask(t, b, desk, "[Pat]: please ask me before posting"); !strings.Contains(got, `@limit set {"connector": "team-slack", "action": "send", "mode": "ask"}`) {
		t.Errorf("limit = %q", got)
	}
	if got := ask(t, b, desk, "Results of your actions:\n- @limit set {}: ok\n  from now on, send on team-slack waits for the person's yes\n\nContinue, and answer the person."); !strings.Contains(got, "ask you before posting") {
		t.Errorf("limit set = %q", got)
	}
	if got := ask(t, b, desk, "[Pat]: tell every kitty that I work from Lima"); !strings.Contains(got, `@memory remember {"text": "I work from Lima", "scope": "shared"}`) {
		t.Errorf("shared = %q", got)
	}
	if got := ask(t, b, desk, "Results of your actions:\n- @memory remember {}: ok\n  proposed to every kitty (id a1)\n\nContinue."); !strings.Contains(got, "once you say yes") {
		t.Errorf("proposed = %q", got)
	}
	if got := ask(t, b, desk, "[Pat]: please remember that I like short answers"); !strings.Contains(got, `@memory remember {"text": "I like short answers"}`) {
		t.Error(got)
	}
	if got := ask(t, b, desk, "Results of your actions:\n- @memory remember {}: ok\n  noted (user, id a1)\n\nContinue, and answer the person."); !strings.Contains(got, "remember that") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "Results of your actions:\n- @connector team-slack {}: ok\n  held: the person has to approve this first (request x).\n\nContinue"); !strings.Contains(got, "approval") {
		t.Error(got)
	}
	prompt := "Current notes:\n[user] Answer in Spanish\n[work] Dates twice\n[user] Answer in Spanish\n\nThe person's latest feedback, oldest first:\n- down | asked: x | the kitty did: y | the person said: too long\n- up | asked: x\n- down | asked: x | the person said:  \n"
	if got := ask(t, b, "You keep the memory of a kitty, an AI assistant", prompt); got != `[{"scope": "user", "text": "Answer in Spanish"}, {"scope": "work", "text": "Dates twice"}, {"scope": "user", "text": "Correction: too long"}]` {
		t.Errorf("distilled = %s", got)
	}
	if got := ask(t, b, "You keep the memory of a kitty", "Current notes:\n(none)\n"); got != "[]" {
		t.Errorf("nothing to keep = %s", got)
	}
	if got := ask(t, b, "You keep the running summary of a long conversation", "Summary so far"); !strings.Contains(got, "planning the launch") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[scheduler]: Goal: Inbox\nLook at it.\n\nWhy now: the schedule"); !strings.Contains(got, "Checked **Inbox**") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[scheduler]: Goal: Triage\nLook.\n\nWhy now: an event from github (issues):\nissue #1"); !strings.Contains(got, "Something arrived for **Triage**") {
		t.Error(got)
	}
	if firstConnector("x You can use these external services y\n\nno list") != "" || firstConnector("nothing") != "" {
		t.Error("firstConnector without a list")
	}
	if firstConnector("You can use these external services y\n@connector coder {}\nThe services:\n- coder: runs code\n- team-slack: posts to #launch\n") != "team-slack" || firstConnector("You can use these external services y\n- coder: runs code\n- wiki: notes\nYour team:\n- bo: x\n") != "coder" {
		t.Error("firstConnector prefers a messaging service, else the first")
	}
	if got := ask(t, b, desk, "[Pat]: plan the launch"); !strings.Contains(got, "1. Research") || !strings.Contains(got, "@artifact save") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[artifact launch-plan.md] saved"); !strings.Contains(got, "launch-plan.md") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[Pat]: @mimi what do you think?"); !strings.Contains(got, "Mimi here") {
		t.Error(got)
	}
	if got := ask(t, b, desk, "[Pat]: "+strings.Repeat("x", 80)); !strings.Contains(got, "…") {
		t.Error(got)
	}
	seen := []string{}
	for i := 0; i < 3; i++ {
		seen = append(seen, ask(t, b, desk, "Results of your actions:\n- ok"))
	}
	if !strings.Contains(seen[0], "@tool click") || !strings.Contains(seen[1], "@tool scroll") || !strings.Contains(seen[2], "@tool done") {
		t.Errorf("rounds = %v", seen)
	}
}

func TestDesktop(t *testing.T) {
	d := NewDesktop()
	ctx := context.Background()
	if id, err := d.Up(ctx, container.Spec{Name: "kitty-a"}); err != nil || id != "demo-kitty-a" {
		t.Error("Up")
	}
	if err := d.Stop(ctx, "kitty-a"); err != nil {
		t.Error(err)
	}
	if list, _ := d.List(ctx); len(list) != 1 || list[0].Running || list[0].Status != "Exited" {
		t.Errorf("List = %+v", list)
	}
	_ = d.Start(ctx, "kitty-a")
	if list, _ := d.List(ctx); !list[0].Running {
		t.Error("Start")
	}
	empty, _ := d.Screenshot(ctx, "kitty-a")
	if _, err := d.Exec(ctx, "kitty-a"); err != nil {
		t.Error(err)
	}
	if out, _ := d.Exec(ctx, "kitty-a", "kitty-open", "https://example.com"); out != "opened https://example.com" {
		t.Error(out)
	}
	opened, _ := d.Screenshot(ctx, "kitty-a")
	_, _ = d.Exec(ctx, "kitty-a", "xdotool", "mousemove", "1", "1", "click", "1")
	clicked, _ := d.Screenshot(ctx, "kitty-a")
	if out, _ := d.Exec(ctx, "kitty-a", "ls"); !strings.HasPrefix(out, "(demo) ls") {
		t.Error(out)
	}
	for _, png := range [][]byte{empty, opened, clicked} {
		if !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Error("not a PNG")
		}
	}
	if bytes.Equal(empty, opened) || bytes.Equal(opened, clicked) {
		t.Error("the screenshots change with the state")
	}
	_ = d.Remove(ctx, "kitty-a")
	if list, _ := d.List(ctx); len(list) != 0 {
		t.Error("Remove")
	}
}

// The demo's display streams its drawing again when it changes, keeps a clipboard and takes a
// theme, like a real one.
func TestDesktopStreamAndClipboard(t *testing.T) {
	old := streamEvery
	streamEvery = time.Millisecond
	t.Cleanup(func() { streamEvery = old })
	d := NewDesktop()
	ctx, cancel := context.WithCancel(context.Background())
	rc, err := d.Stream(ctx, "kitty-a", 8, 70)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(rc)
	first, err := container.ReadFrame(r)
	if err != nil || !bytes.HasPrefix(first, []byte("\x89PNG")) {
		t.Fatalf("first frame = %d bytes %v", len(first), err)
	}
	_, _ = d.Exec(ctx, "kitty-a", "kitty-open", "https://example.com")
	second, err := container.ReadFrame(r)
	if err != nil || bytes.Equal(first, second) {
		t.Errorf("a changed display sends a new picture: %v", err)
	}
	cancel()
	_ = rc.Close()
	if out, _ := d.Exec(ctx, "kitty-a", "kitty-clip", "set", "hola"); out != "set" {
		t.Errorf("set = %q", out)
	}
	if out, _ := d.Exec(ctx, "kitty-a", "kitty-clip", "get"); out != "hola" {
		t.Errorf("get = %q", out)
	}
	if out, _ := d.Exec(ctx, "kitty-a", "kitty-theme", "Numix"); out != "theme Numix" {
		t.Errorf("theme = %q", out)
	}
}

func TestDemoBrainNamesTheAttachedFiles(t *testing.T) {
	r, err := NewBrain().Complete(context.Background(), []provider.Message{
		{Role: "system", Content: "You are Mimi, a kitty"},
		{Role: "user", Content: "[User]: look\n\n[Attached file: plan.pdf (pdf, 2 KB)]\n\n[Attached file: cat.png (image, 1 KB)]"}})
	if err != nil || !strings.Contains(r.Content, "**plan.pdf** and **cat.png**") || !strings.Contains(r.Content, "them") {
		t.Fatalf("%q %v", r.Content, err)
	}
	r, _ = NewBrain().Complete(context.Background(), []provider.Message{{Role: "user", Content: "[Attached file: a.md (text, 1 KB)]"}})
	if !strings.Contains(r.Content, "**a.md**") || !strings.Contains(r.Content, "read through it") {
		t.Fatalf("%q", r.Content)
	}
}

func TestDemoMachineMemory(t *testing.T) {
	d := NewDesktop()
	ctx := context.Background()
	out, _ := d.Exec(ctx, "kitty-a", kitty.MemoryArgv...)
	if m, ok := kitty.ParseMemory(out); !ok || m.TotalMB != 2048 || len(m.Top) == 0 {
		t.Errorf("memory = %+v %v", m, ok)
	}
	if out, _ := d.Exec(ctx, "kitty-a", "sh", "-c", "true"); !strings.HasPrefix(out, "(demo)") {
		t.Errorf("other sh = %q", out)
	}
	if d.SetLimits(ctx, "kitty-a", 1, 1) != nil {
		t.Error("set limits")
	}
	if s, _ := d.LimitsStale(ctx, "kitty-a", 1, 1); s {
		t.Error("stale")
	}
	if n, _ := d.EngineMemoryMB(ctx); n != 16384 {
		t.Error("engine")
	}
}

func TestNamedChat(t *testing.T) {
	b := &Brain{}
	got := ask(t, b, "You name a conversation between a person and AI assistants", "Current title: x\n\nThe conversation:\n[You]: plan the launch of the new app on friday please\n[mimi]: sure")
	if !strings.Contains(got, `"title":"Plan the launch of the new app"`) || !strings.Contains(got, `"description":"Work through plan the launch`) {
		t.Errorf("named = %s", got)
	}
}

func TestProposesADescription(t *testing.T) {
	b := &Brain{}
	if got := ask(t, b, "You are mimi, x", "Change of plans: book the ferry to Castro."); got != "@describe propose book the ferry to Castro." {
		t.Errorf("proposal = %q", got)
	}
	if got := ask(t, b, "You are mimi, x", "Results of your actions:\n- @describe propose x: ok\n  proposed: the person sees it"); !strings.Contains(got, "proposed a new description") {
		t.Errorf("after = %q", got)
	}
}
