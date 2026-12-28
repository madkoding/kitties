package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/madkoding/kitties/internal/chat"
)

// WHO ELSE IS AT WORK ON AN ANSWER, in the terminal.
//
// The page has a panel for it; here it is written as it happens, over the answer: the kitties that
// help, and each reader of an ultracode review with what it looked for, how long it took, what it
// spent and what it found.

// looksFor is what each reader looks for, as a person says it.
var looksFor = map[string]string{
	chat.LooksCorrectness:  "what is wrong",
	chat.LooksCompleteness: "what is missing",
	chat.LooksSafety:       "what could hurt you",
	chat.LooksRefute:       "refuting them",
}

// crewLog writes the kitties that help and the readers of one message's answers, each thing once.
type crewLog struct {
	w      io.Writer
	helped []chat.Helper
	begun  []chat.Reader
	over   []chat.Reader
}

// watchCrew writes who is at work while a message is answered, until the function it returns is
// called: nothing is written after that.
func (a *app) watchCrew(id string, log *crewLog) func() {
	events, unsubscribe := a.chats.Subscribe(id)
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-quit:
				return
			case <-events:
				if sess, err := a.chats.Get(id); err == nil {
					log.show(sess.Readers, sess.Helping)
				}
			}
		}
	}()
	return func() {
		unsubscribe()
		close(quit)
		<-done
	}
}

// ended writes what was not yet of the readers of an answer that is ready.
func (l *crewLog) ended(t chat.Turn) {
	if t.Review != nil {
		l.show(t.Review.Log, nil)
	}
}

// show writes what is new in what a chat says of who is at work.
func (l *crewLog) show(readers []chat.Reader, helping []chat.Helper) {
	for _, h := range helping {
		if h.Queued || hasHelper(l.helped, h) {
			continue
		}
		l.helped = append(l.helped, h)
		fmt.Fprintf(l.w, "  · %s helps %s: %s\n", h.Kitty, h.From, firstLine(h.Task))
	}
	for _, r := range readers {
		if !has(l.begun, r) {
			l.begin(r, readers)
		}
		if r.Ended() && !has(l.over, r) {
			l.over = append(l.over, r)
			l.end(r, readers)
		}
	}
}

// begin writes that a review starts (once for all its readers), or that another reader takes on its
// findings.
func (l *crewLog) begin(r chat.Reader, all []chat.Reader) {
	if r.Looks == chat.LooksRefute {
		l.begun = append(l.begun, r)
		fmt.Fprintf(l.w, "  · another reader tries to refute %s\n", count(r.Checks, "finding"))
		return
	}
	var looks []string
	for _, x := range all {
		if x.Kitty == r.Kitty && x.Round == r.Round && x.Looks != chat.LooksRefute {
			l.begun = append(l.begun, x)
			looks = append(looks, looksFor[x.Looks])
		}
	}
	again := ""
	if r.Round > 1 {
		again = " again"
	}
	fmt.Fprintf(l.w, "  · %s on %s's answer%s: %s\n", count(len(looks), "reader"), r.Kitty, again, strings.Join(looks, ", "))
}

// end writes how a reader ended, with what it found; the one that refutes, with every verdict.
func (l *crewLog) end(r chat.Reader, all []chat.Reader) {
	mark, how := "✓", "nothing found"
	switch {
	case r.State == chat.ReaderFailed:
		mark, how = "✗", "could not finish: "+r.Error
	case r.Looks == chat.LooksRefute:
		how = fmt.Sprintf("%d of %d refuted", r.Fell, r.Checks)
	case len(r.Found) > 0:
		mark, how = "!", count(len(r.Found), "finding")
	}
	fmt.Fprintf(l.w, "  %s %s: %s%s\n", mark, looksFor[r.Looks], how, spent(r))
	if r.Said != "" {
		fmt.Fprintf(l.w, "      it said: %s\n", r.Said)
	}
	if r.Looks != chat.LooksRefute {
		for _, f := range r.Found {
			fmt.Fprintf(l.w, "      - %s\n", f.Text)
		}
		return
	}
	told := map[string]bool{}
	for _, x := range all {
		if x.Kitty != r.Kitty || x.Round != r.Round {
			continue
		}
		for _, f := range x.Found {
			word := map[string]string{chat.FindingStands: "stands", chat.FindingFell: "refuted", chat.FindingLeft: "not passed on"}[f.Verdict]
			if word == "" || told[strings.ToLower(f.Text)] {
				continue
			}
			told[strings.ToLower(f.Text)] = true
			fmt.Fprintf(l.w, "      - %s: %s\n", word, f.Text)
			if f.Why != "" {
				fmt.Fprintf(l.w, "        because %s\n", f.Why)
			}
		}
	}
}

// printHelp says how the subtasks handed to other kitties went.
func printHelp(w io.Writer, handed []chat.Delegation) {
	for _, d := range handed {
		if d.Error != "" {
			fmt.Fprintf(w, "  [%s could not help: %s]\n", d.Kitty, firstLine(chat.Plain(d.Error)))
		} else {
			fmt.Fprintf(w, "  [%s helped: done]\n", d.Kitty)
		}
	}
}

// spent is how long a reader took and the tokens it used, when they are known.
func spent(r chat.Reader) string {
	var parts []string
	if !r.Since.IsZero() && !r.Until.IsZero() {
		took := r.Until.Sub(r.Since)
		if took < 10*time.Second {
			parts = append(parts, took.Round(100*time.Millisecond).String())
		} else {
			parts = append(parts, took.Round(time.Second).String())
		}
	}
	if n := r.Usage.Input + r.Usage.Output; n > 0 {
		parts = append(parts, tokens(n)+" tokens")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// tokens is a number of tokens the way a person reads one: 950, 48.2k, 1.3M.
func tokens(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 1_000_000:
		return strconv.FormatFloat(float64(n)/1000, 'f', 1, 64) + "k"
	}
	return strconv.FormatFloat(float64(n)/1_000_000, 'f', 1, 64) + "M"
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func has(list []chat.Reader, r chat.Reader) bool {
	for _, x := range list {
		if x.Same(r) {
			return true
		}
	}
	return false
}

func hasHelper(list []chat.Helper, h chat.Helper) bool {
	for _, x := range list {
		if x.KittyID == h.KittyID && x.Chat == h.Chat && x.Since.Equal(h.Since) {
			return true
		}
	}
	return false
}
