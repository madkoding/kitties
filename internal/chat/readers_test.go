package chat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/madkoding/kitties/internal/provider"
)

// byLooks is the readers of a log by review and what they look for.
func byLooks(log []Reader) map[string]Reader {
	out := map[string]Reader{}
	for _, r := range log {
		out[strings.Repeat("again ", r.Round-1)+r.Looks] = r
	}
	return out
}

// The answer keeps what each reader did in each review: how it ended, how long it took, what it
// spent, what it found and what the one that refutes said of it.
func TestTheLogOfTheReaders(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 40.", "It is 42.")
	e.reader = func(system string) (string, error) {
		switch {
		case e.said() > 3:
			return "None.", nil
		case strings.Contains(system, "what is wrong:"):
			return "1st pass\nFINDING: the total is 40, the record says 42\nFINDING: it could rain", nil
		case strings.Contains(system, "what is missing:"):
			return "FINDING: The total is 40, the record says 42\nFINDING: no currency", nil
		}
		return "All of it looks safe to me.", nil
	}
	e.refuter = func(string) (string, error) {
		return "1. STANDS: the echo said 42\n**2 FALLS** — only possible in theory\n9 FALLS: there is no such finding", nil
	}
	turns, err := s.Send(context.Background(), sess.ID, "sum")
	if err != nil {
		t.Fatal(err)
	}
	r := turns[0].Review
	if r == nil || len(r.Log) != 7 || r.Readers != 7 {
		t.Fatalf("the review: %+v", r)
	}
	for _, x := range r.Log {
		if x.State != ReaderDone || x.Kitty != "ana" || x.Since.IsZero() || x.Until.Before(x.Since) || x.Usage != (provider.Usage{Input: 10, Output: 5}) || x.Error != "" {
			t.Errorf("a reader: %+v", x)
		}
	}
	log := byLooks(r.Log)
	const total = "he total is 40, the record says 42"
	if got := log[LooksCorrectness].Found; len(got) != 2 || got[0] != (Finding{"t" + total, FindingStands, "the echo said 42"}) ||
		got[1] != (Finding{"it could rain", FindingFell, "only possible in theory"}) {
		t.Errorf("what is wrong: %+v", got)
	}
	// Two readers that found the same share its verdict, and one the refuter says nothing of stands.
	if got := log[LooksCompleteness].Found; len(got) != 2 || got[0] != (Finding{"T" + total, FindingStands, "the echo said 42"}) ||
		got[1] != (Finding{"no currency", FindingStands, ""}) {
		t.Errorf("what is missing: %+v", got)
	}
	if got := log[LooksSafety]; len(got.Found) != 0 || got.Said != "All of it looks safe to me." {
		t.Errorf("what could hurt: %+v", got)
	}
	if got := log[LooksRefute]; got.Checks != 3 || got.Fell != 1 || got.Said != "" {
		t.Errorf("the one that refutes: %+v", got)
	}
	if got := log["again "+LooksCorrectness]; got.Round != 2 || len(got.Found) != 0 || got.Said != "" {
		t.Errorf("the second review: %+v", got)
	}
	if after, _ := s.Get(sess.ID); len(after.Readers) != 0 || after.Reviewing != 0 || len(after.Turns[1].Review.Log) != 7 {
		t.Errorf("after the answer the chat shows %+v", after.Readers)
	}
}

// said counts the readers that have started.
func (e *eyes) said() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.read)
}

// While they read, the chat shows who reads and who waits its turn, and what the ones before
// found; the list of chats does not say it.
func TestTheReadersAtWork(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 42.")
	s.SetParallel(func() int { return 1 })
	started, goOn := make(chan string), make(chan bool)
	e.reader = func(system string) (string, error) {
		started <- system
		<-goOn
		return "FINDING: " + map[bool]string{true: "wrong", false: "other"}[strings.Contains(system, "what is wrong:")], nil
	}
	e.refuter = func(string) (string, error) {
		started <- "refute"
		<-goOn
		return "1 FALLS: no\n2 FALLS: no", nil
	}
	events, stop := s.Subscribe(sess.ID)
	defer stop()
	done := make(chan []Turn, 1)
	go func() {
		turns, _ := s.Send(context.Background(), sess.ID, "sum")
		done <- turns
	}()
	states := func() (now map[string]int, all int) {
		c, err := s.Get(sess.ID)
		if err != nil {
			t.Fatal(err)
		}
		now = map[string]int{}
		for _, r := range c.Readers {
			now[r.State]++
		}
		if open := now[ReaderWaiting] + now[ReaderReading]; c.Reviewing != open {
			t.Errorf("reviewing %d, %+v", c.Reviewing, c.Readers)
		}
		return now, len(c.Readers)
	}
	for i := range 3 {
		<-started
		if now, all := states(); all != 3 || now[ReaderReading] != 1 || now[ReaderWaiting] != 2-i || now[ReaderDone] != i {
			t.Errorf("reader %d: %v", i, now)
		}
		if listed := s.List(); len(listed) != 1 || listed[0].Readers != nil {
			t.Error("the list of chats tells what the readers do")
		}
		goOn <- true
	}
	<-started
	c, _ := s.Get(sess.ID)
	last := c.Readers[len(c.Readers)-1]
	if len(c.Readers) != 4 || last.Looks != LooksRefute || last.State != ReaderReading || last.Checks != 2 || c.Reviewing != 1 {
		t.Errorf("refuting: %+v", c.Readers)
	}
	if f := byLooks(c.Readers)[LooksCorrectness].Found; len(f) != 1 || f[0].Verdict != "" {
		t.Errorf("a finding nobody refuted yet: %+v", f)
	}
	goOn <- true
	if turns := <-done; len(turns) != 1 || turns[0].Review.Log[0].Found[0].Verdict != FindingFell {
		t.Errorf("the answer: %+v", turns)
	}
	for ev := range events {
		if ev.Type == "turn" && ev.Index == 1 {
			break // every change before it was told
		}
		if ev.Type != "turn" && ev.Type != "helping" {
			t.Errorf("event %+v", ev)
		}
	}
}

// What a reader quotes is masked for the person and whole for the kitty that has to fix it.
func TestTheReadersKeepSecrets(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 42.", "It is 42.")
	e.reader = func(system string) (string, error) {
		if strings.Contains(system, "what could hurt") {
			return "FINDING: it shows the password: hunter2 \x1b[31mof ana@example.com, +56 9 1234 5678, for $1.250.000", nil
		}
		return "NONE", nil
	}
	e.refuter = func(string) (string, error) { return "1 STANDS: password: hunter2 is in the answer", nil }
	turns, err := s.Send(context.Background(), sess.ID, "sum")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(turns[0].Review)
	if kept := string(data); strings.Contains(kept, "hunter2") || strings.Contains(kept, "ana@") || strings.Contains(kept, "u001b") || strings.Contains(kept, "1234") || !strings.Contains(kept, "$1.250.000") || strings.Count(kept, mask) < 4 {
		t.Errorf("the person sees %s", kept)
	}
	if back := e.seen[2][len(e.seen[2])-1].Content; !strings.Contains(back, "password: hunter2") {
		t.Errorf("the kitty cannot tell what to fix:\n%s", back)
	}
}

// A reader that could not finish says why, in plain words, and what is over the limit of a review
// is told as not passed on.
func TestTheReadersThatFail(t *testing.T) {
	s, sess, e := ultraService(t, useEcho, "It is 42.", "It is 42.")
	e.reader = func(system string) (string, error) {
		switch {
		case strings.Contains(system, "what is wrong:"):
			return strings.Repeat("FINDING: a\nFINDING: b\nFINDING: c\nFINDING: d\n", 3), nil
		case strings.Contains(system, "what is missing:"):
			return "FINDING: e\nFINDING: f\nFINDING: g\nFINDING: h\nFINDING: i", nil
		}
		return "", errors.New("HTTP 429 slow down")
	}
	e.refuter = func(string) (string, error) { return " ", nil }
	turns, _ := s.Send(context.Background(), sess.ID, "sum")
	log := byLooks(turns[0].Review.Log)
	if got := log[LooksSafety]; got.State != ReaderFailed || !strings.Contains(got.Error, "asks to wait") || got.Usage != (provider.Usage{}) {
		t.Errorf("refused: %+v", got)
	}
	if got := log[LooksRefute]; got.State != ReaderFailed || got.Error != errSilent.Error() || turns[0].Review.Readers != 2 {
		t.Errorf("silent: %+v", got)
	}
	if got := log[LooksCompleteness].Found; len(got) != 5 || got[3].Verdict != FindingStands || got[4].Verdict != FindingLeft {
		t.Errorf("over the limit: %+v", got)
	}
}

// A task on the desktop shows its readers while it goes on, and its turn has them when it ends; a
// gateway that starts again shows nobody at work.
func TestTheReadersOfATask(t *testing.T) {
	s, _, sa := deskService(t, `@tool click {"x": 1, "y": 2}`, `@tool done {"summary": "It is 42."}`)
	e := &eyes{scripted: sa}
	s.fleet.(*deskFleet).brains["a1"] = e
	sess, _ := s.Create("", []string{"ana"})
	_, _ = s.SetUltracode(sess.ID, true)
	if _, err := s.Send(context.Background(), sess.ID, "sum"); err != nil {
		t.Fatal(err)
	}
	s.Wait()
	after, _ := s.Get(sess.ID)
	if len(after.Readers) != 0 || after.Turns[1].Review == nil || len(after.Turns[1].Review.Log) != 3 {
		t.Errorf("after the task: %+v, %+v", after.Readers, after.Turns[1].Review)
	}
	s.mu.Lock()
	s.sessions[sess.ID].Readers, s.sessions[sess.ID].Reviewing = []Reader{{State: ReaderReading, Since: time.Now()}}, 1
	_ = s.save(s.sessions[sess.ID])
	s.mu.Unlock()
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Get(sess.ID); len(again.Readers) != 0 || again.Reviewing != 0 {
		t.Errorf("after a restart: %+v", again.Readers)
	}
	// A chat deleted meanwhile is no trouble.
	u := &ultra{log: []Reader{{}}}
	s.setReader("gone", u, 0, func(r *Reader) { r.State = ReaderDone })
	s.dropReaders("gone")
}
