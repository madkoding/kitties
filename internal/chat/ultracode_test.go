package chat

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madkoding/kitties/internal/budget"
	"github.com/madkoding/kitties/internal/kitty"
	"github.com/madkoding/kitties/internal/provider"
)

// eyes is a brain that also reads: the calls of a review are answered by reader and refuter, the
// rest is the script.
type eyes struct {
	*scripted
	mu       sync.Mutex
	reader   func(system string) (string, error)
	refuter  func(text string) (string, error)
	read     []string
	refuted  []string
	mostRead int
	now      int
}

func (e *eyes) Complete(ctx context.Context, m []provider.Message) (provider.Reply, error) {
	usage := provider.Usage{Input: 10, Output: 5}
	switch {
	case strings.HasPrefix(m[0].Content, "You review work"):
		e.mu.Lock()
		e.now++
		e.mostRead = max(e.mostRead, e.now)
		e.read = append(e.read, m[1].Content)
		e.mu.Unlock()
		time.Sleep(time.Millisecond)
		e.mu.Lock()
		e.now--
		e.mu.Unlock()
		if e.reader == nil {
			return provider.Reply{Content: "NONE", Usage: usage}, nil
		}
		text, err := e.reader(m[0].Content)
		return provider.Reply{Content: text, Usage: usage}, err
	case strings.HasPrefix(m[0].Content, "Reviewers reported"):
		e.mu.Lock()
		e.refuted = append(e.refuted, m[1].Content)
		e.mu.Unlock()
		if e.refuter == nil {
			return provider.Reply{Content: "1. STANDS: the record shows it", Usage: usage}, nil
		}
		text, err := e.refuter(m[1].Content)
		return provider.Reply{Content: text, Usage: usage}, err
	}
	return e.scripted.Complete(ctx, m)
}

// wrong is a reader that finds one thing, and only where it looks for what is wrong.
func wrong(system string) (string, error) {
	if strings.Contains(system, "what is wrong:") {
		return "**FINDING:** the total is 40, the record says 42", nil
	}
	return "NONE", nil
}

// ultraService is a chat of ana's with ultracode on over a script.
func ultraService(t *testing.T, replies ...string) (*Service, *Session, *eyes) {
	t.Helper()
	f, sa, _, _ := fleet(t)
	f.kitties["a1"].Desktop = false
	sa.replies = replies
	e := &eyes{scripted: sa}
	f.brains["a1"] = e
	s := service(t, f)
	sess, err := s.Create("", []string{"ana"})
	if err != nil {
		t.Fatal(err)
	}
	if sess.Ultracode {
		t.Fatal("ultracode is on by itself")
	}
	if sess, err = s.SetUltracode(sess.ID, true); err != nil || !sess.Ultracode {
		t.Fatalf("turning it on: %v", err)
	}
	return s, sess, e
}

const useEcho = `@connector echo {"say": "42"}`

func TestUltracodeRequest(t *testing.T) {
	for text, want := range map[string]struct {
		request string
		asked   bool
	}{
		"/ultracode sum the bills":             {"sum the bills", true},
		"/Ultracode\nsum\nthe bills":           {"sum\nthe bills", true},
		"sum the bills, ultracode":             {"sum the bills, ultracode", true},
		"Ultracode. Sum the bills":             {"Ultracode. Sum the bills", true},
		"what does `ultracode` do?":            {"what does `ultracode` do?", false},
		"read ultracode.md and ultracode-2":    {"read ultracode.md and ultracode-2", false},
		"open https://x.cl/ultracode":          {"open https://x.cl/ultracode", false},
		"myultracode, ultracode_2":             {"myultracode, ultracode_2", false},
		"/ultracode":                           {"/ultracode", false},
		"sum the bills":                        {"sum the bills", false},
		"see ultracode.md, then use ultracode": {"see ultracode.md, then use ultracode", true},
	} {
		if request, asked := UltracodeRequest(text); request != want.request || asked != want.asked {
			t.Errorf("%q: %q %v", text, request, asked)
		}
	}
}

// The answer of a kitty that did something is read by three readers with one job each before it is
// given; what stands goes back, and the fixed answer is read again.
func TestUltracodeReviewsTheAnswer(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "The total is 40.", "The total is 42.")
	calls := 0
	e.reader = func(system string) (string, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if calls++; calls <= 3 {
			return wrong(system)
		}
		return "None.", nil
	}
	turns, err := s.Send(context.Background(), sess.ID, "sum the bills")
	if err != nil {
		t.Fatal(err)
	}
	got := turns[0]
	if got.Text != "The total is 42." {
		t.Errorf("the answer: %q", got.Text)
	}
	if got.Review == nil || got.Review.Readers != 7 || len(got.Review.Open) != 0 || got.Review.Late || got.Review.Missed {
		t.Errorf("the review: %+v", got.Review)
	}
	if u := got.Usage; u.Input != 3+7*10 {
		t.Errorf("what the readers cost is not in the turn's usage: %+v", u)
	}
	if !strings.Contains(e.read[0], "sum the bills") || !strings.Contains(e.read[0], "echoed") || !strings.Contains(e.read[0], "The total is 40.") {
		t.Errorf("a reader was given:\n%s", e.read[0])
	}
	main := e.seen
	if !strings.Contains(main[0][0].Content, "ULTRACODE is on") || !strings.Contains(main[0][0].Content, "up to 4 run at the same time") {
		t.Error("the kitty was not told how to work")
	}
	back := main[2][len(main[2])-1].Content
	if !strings.Contains(back, "1. the total is 40, the record says 42") {
		t.Errorf("sent back with:\n%s", back)
	}
	if after, _ := s.Get(sess.ID); after.Reviewing != 0 {
		t.Error("the chat still shows readers at work")
	}
}

// What a reader could refute is dropped; a refuter that says nothing, or fails, drops nothing.
func TestUltracodeRefutes(t *testing.T) {
	for name, tc := range map[string]struct {
		says string
		err  error
		back bool
	}{
		"falls":  {"1 FALLS: the record says 40", nil, false},
		"stands": {"1: STANDS", nil, true},
		"silent": {"I cannot tell", nil, true},
		"empty":  {"", nil, true},
		"fails":  {"", errors.New("down"), true},
	} {
		s, sess, e := ultraService(t, useEcho, "It is 40.", "It is 42.", "It is 43.")
		e.reader = wrong
		e.refuter = func(string) (string, error) { return tc.says, tc.err }
		turns, err := s.Send(context.Background(), sess.ID, "sum")
		if err != nil || (turns[0].Text != "It is 40.") != tc.back {
			t.Errorf("%s: %q %v", name, turns[0].Text, err)
		}
	}
}

// The kitty has the last word: an answer it stands by goes out with what is open named, and one that
// keeps changing goes out after the last review, said to be unread.
func TestUltracodeEnds(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 40.", "It is 40.")
	e.reader = wrong
	turns, _ := s.Send(context.Background(), sess.ID, "sum")
	if r := turns[0].Review; turns[0].Text != "It is 40." || r == nil || len(r.Open) != 1 || r.Late {
		t.Errorf("stood by: %q %+v", turns[0].Text, r)
	}
	s, sess, e = ultraService(t, useEcho, "It is 40.", "It is 41.", "It is 43.")
	e.reader = wrong
	turns, _ = s.Send(context.Background(), sess.ID, "sum")
	if r := turns[0].Review; turns[0].Text != "It is 43." || r == nil || !r.Late || len(r.Open) != 0 || r.Readers != 8 {
		t.Errorf("kept changing: %q %+v", turns[0].Text, r)
	}
}

// A review that cannot be done never holds the answer, and is never told as done.
func TestUltracodeWithoutReaders(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 42.")
	e.reader = func(string) (string, error) { return "", errors.New("busy") }
	turns, err := s.Send(context.Background(), sess.ID, "sum")
	if err != nil || turns[0].Text != "It is 42." || turns[0].Review == nil || !turns[0].Review.Missed {
		t.Errorf("%q %+v %v", turns[0].Text, turns[0].Review, err)
	}
	// The kitty that cannot go on after a review gives the answer it had.
	s, sess, e = ultraService(t, useEcho, "It is 40.")
	e.reader, e.err, e.errAfter = wrong, errors.New("down"), 2
	turns, err = s.Send(context.Background(), sess.ID, "sum")
	if err != nil || turns[0].Text != "It is 40." || len(turns[0].Review.Open) != 1 {
		t.Errorf("%q %+v %v", turns[0].Text, turns[0].Review, err)
	}
	// And so does the one whose last round went to a tool.
	s, sess, e = ultraService(t, useEcho, "It is 40.", useEcho)
	f, _ := s.fleet.Get("ana")
	f.Limits.Attended, s.MaxRounds, e.reader = true, 3, wrong
	turns, _ = s.Send(context.Background(), sess.ID, "sum")
	if !strings.HasPrefix(turns[0].Text, "It is 40.") || !strings.Contains(turns[0].Text, "paused after 3 rounds") {
		t.Errorf("%q", turns[0].Text)
	}
}

// Words alone are not reviewed for having it on, and are when the message itself asked; the chat's
// setting does not change with it, and what others write never counts.
func TestUltracodeOfOneMessage(t *testing.T) {
	s, sess, e := ultraService(t, "hello")
	turns, _ := s.Send(context.Background(), sess.ID, "hi")
	if len(e.read) != 0 || turns[0].Review != nil {
		t.Error("a greeting was reviewed")
	}
	if sess, _ = s.SetUltracode(sess.ID, false); sess.Ultracode {
		t.Fatal("it did not turn off")
	}
	ctx := WithUltracode(context.Background())
	turns, _ = s.Send(ctx, sess.ID, "is it safe?")
	if len(e.read) != 3 || turns[0].Review == nil {
		t.Errorf("asked for in the message: %d readers, %+v", len(e.read), turns[0].Review)
	}
	got, _ := s.Get(sess.ID)
	if got.Ultracode || got.Turns[0].Ultracode || !got.Turns[2].Ultracode {
		t.Errorf("the marks: chat %v, turns %+v", got.Ultracode, got.Turns)
	}
	if _, _ = s.Send(context.Background(), sess.ID, "and now?"); len(e.read) != 3 {
		t.Error("the next message is reviewed too")
	}
	if _, _ = s.SendAs(ctx, sess.ID, "Ana (+569)", "ultracode", nil); len(e.read) != 3 {
		t.Error("somebody else's message turned it on")
	}
}

// It is for the person's own chats, new ones start with it when the settings say so, and the
// threads of the kitties never do.
func TestWhereUltracodeGoes(t *testing.T) {
	s, sess, _ := ultraService(t, "ok")
	if _, err := s.SetUltracode("nope", true); err == nil {
		t.Error("no such chat")
	}
	for name, change := range map[string]func(*Session){
		"exposed": func(x *Session) { x.Exposed = true }, "goal": func(x *Session) { x.Goal = "g1" },
		"hand-over": func(x *Session) { x.Owner, x.Depth = "b1", 1 },
	} {
		other, _ := s.Create("", []string{"ana"})
		change(s.sessions[other.ID])
		if _, err := s.SetUltracode(other.ID, true); !errors.Is(err, ErrNoUltracode) {
			t.Errorf("%s: %v", name, err)
		}
		s.sessions[other.ID].Ultracode = true
		if s.ultraFor(s.sessions[other.ID]) != nil {
			t.Errorf("%s runs with it", name)
		}
	}
	if s.ultraFor(&Session{Ultracode: true}) != nil {
		t.Error("a chat with nothing asked has nothing to review")
	}
	s.SetUltracodeDefault(func() bool { return true })
	if fresh, _ := s.Create("", []string{"ana"}); !fresh.Ultracode {
		t.Error("a new chat starts without it")
	}
	ana, _ := s.fleet.Get("ana")
	bo, _ := s.fleet.Get("bo")
	did, err := s.delegationChat(ana, bo, 1)
	if thread, _ := s.Get(did); err != nil || thread.Ultracode {
		t.Errorf("the thread between two kitties has it: %v", err)
	}
	// A kitty with nobody to hand work to is told to go over it by itself.
	s.MaxDepth = 0
	if p := s.ultraPrompt(&ultra{}, ana); !strings.Contains(p, "You work alone here") {
		t.Errorf("prompt: %s", p)
	}
	s.dir = "/dev/null/nowhere"
	if _, err := s.SetUltracode(sess.ID, false); err == nil {
		t.Error("a chat that cannot be saved must say so")
	}
}

// The day's tokens stop the readers too, and hand-overs at once bound how many read at a time.
func TestUltracodeKeepsTheBudgets(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 42.")
	s.SetParallel(func() int { return 1 })
	if _, err := s.Send(context.Background(), sess.ID, "sum"); err != nil || e.mostRead != 1 || len(e.read) != 3 {
		t.Errorf("%d at once, %d in all, %v", e.mostRead, len(e.read), err)
	}
	store, err := budget.Open(t.TempDir() + "/budget.json")
	if err != nil {
		t.Fatal(err)
	}
	s.SetBudget(store)
	ana, _ := s.fleet.Get("ana")
	ana.Limits.DayTokens = 4
	if _, err := s.freshEyes(context.Background(), ana, e, &ultra{}, "x", "y"); err != nil {
		t.Error("there are tokens left")
	}
	store.AddTokens(ana.ID, 100)
	if _, err := s.freshEyes(context.Background(), ana, e, &ultra{}, "x", "y"); !errors.Is(err, errSpent) ||
		s.reviewAnswer(context.Background(), sess.ID, ana, e, &ultra{asked: true}, "It is 42.", Turn{}) != "" {
		t.Error("a review went past the day's tokens")
	}
}

// A task on the desktop is reviewed when the kitty says it is done: the finding answers the call,
// the review is a step, and its tokens count in the task's.
func TestUltracodeReviewsATask(t *testing.T) {
	s, _, sa := deskService(t, `@tool click {"x": 1, "y": 2}`,
		`@tool done {"summary": "It is 40."}`+"\n"+`@tool click {"x": 3, "y": 4}`, `@tool done {"summary": "It is 42."}`)
	e := &eyes{scripted: sa}
	calls := 0
	e.reader = func(system string) (string, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if calls++; calls <= 3 {
			return wrong(system)
		}
		return "NONE", nil
	}
	s.fleet.(*deskFleet).brains["a1"] = e
	sess, _ := s.Create("", []string{"ana"})
	_, _ = s.SetUltracode(sess.ID, true)
	if _, err := s.Send(context.Background(), sess.ID, "sum"); err != nil {
		t.Fatal(err)
	}
	last := waitDone(t, s, sess.ID).Turns[1]
	if last.Text != "It is 42." || last.Review == nil || last.Review.Readers != 7 {
		t.Errorf("%q %+v", last.Text, last.Review)
	}
	var reviews []string
	for _, st := range last.Steps {
		if st.Action == StepReview {
			reviews = append(reviews, st.Result)
		}
	}
	if len(reviews) != 2 || !strings.Contains(reviews[0], "the total is 40") || reviews[1] != "nothing to fix" {
		t.Errorf("review steps: %q", reviews)
	}
	back := e.seen[2][len(e.seen[2])-1].Content
	if !strings.Contains(back, "Your answer was NOT given yet") || !strings.Contains(back, "not run: the task had ended") {
		t.Errorf("sent back with:\n%s", back)
	}
}

// A task that ends in words is reviewed too, and one that cannot go on after its review keeps the
// answer it had, unless the person stopped it.
func TestUltracodeKeepsTheTasksAnswer(t *testing.T) {
	run := func(limits kitty.Limits, reader func(string) (string, error), errAfter int, replies ...string) Turn {
		t.Helper()
		s, _, sa := deskService(t, replies...)
		e := &eyes{scripted: sa, reader: reader}
		if errAfter > 0 {
			sa.err, sa.errAfter = errors.New("refused"), errAfter
		}
		s.fleet.(*deskFleet).brains["a1"] = e
		ana, _ := s.fleet.Get("ana")
		ana.Limits = limits
		sess, _ := s.Create("", []string{"ana"})
		_, _ = s.SetUltracode(sess.ID, true)
		if _, err := s.Send(context.Background(), sess.ID, "sum"); err != nil {
			t.Fatal(err)
		}
		return waitDone(t, s, sess.ID).Turns[1]
	}
	click := `@tool click {"x": 1, "y": 2}`
	if got := run(kitty.Limits{}, wrong, 0, click, "It is 40.", "It is 40."); got.Text != "It is 40." || len(got.Review.Open) != 1 {
		t.Errorf("in words: %q %+v", got.Text, got.Review)
	}
	if got := run(kitty.Limits{}, wrong, 2, click, "It is 40."); got.Text != "It is 40." || len(got.Review.Open) != 1 || got.NeedsHelp {
		t.Errorf("cut off: %q %+v", got.Text, got.Review)
	}
	if got := run(kitty.Limits{}, func(string) (string, error) { return "", errors.New("busy") }, 0, click, "It is 42."); !got.Review.Missed {
		t.Errorf("with no reader: %+v", got.Review)
	}
	if got := run(kitty.Limits{MaxTokens: 6}, wrong, 0, click, "It is 40."); got.Text != "It is 40." || got.Review != nil {
		t.Errorf("with its tokens spent: %q %+v", got.Text, got.Review)
	}
}

func TestEvidence(t *testing.T) {
	if got := evidence(Turn{}); got != "(no tool was used)" {
		t.Errorf("nothing done: %q", got)
	}
	got := evidence(Turn{
		Delegations: []Delegation{{Kitty: "bo", Task: "count", Result: "4…", Answer: "42"}, {Kitty: "bo", Task: "again", Result: "7"}},
		Steps:       []Step{{Action: StepPlan, Result: "I will look"}, {Action: "click", Args: map[string]any{"x": 1}, Error: "no display"}, {Action: "screenshot"}},
		Artifacts:   []string{"report.md"},
	})
	want := "- handed to bo: count -> 42\n- handed to bo: again -> 7\n- click {\"x\":1} -> FAILED: no display\n- screenshot \n- saved the file report.md\n"
	if got != want {
		t.Errorf("evidence:\n%q\nwant\n%q", got, want)
	}
	long := evidence(Turn{Steps: []Step{{Action: "a", Result: strings.Repeat("ñ", 400)}, {Action: "b", Result: "x"}}, Artifacts: make([]string, 2000)})
	if len(long) > evidenceMax+100 || !strings.HasPrefix(long, "(earlier actions left out)") {
		t.Errorf("%d bytes", len(long))
	}
}
