package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/madkoding/kitties/internal/chat"
	"github.com/madkoding/kitties/internal/provider"
)

// Each thing is written once, as it happens: who helps, what the readers look for, how each ended,
// and what became of what they found.
func TestCrewLog(t *testing.T) {
	var b bytes.Buffer
	l := &crewLog{w: &b}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	step := func(want string, readers []chat.Reader, helping ...chat.Helper) {
		t.Helper()
		b.Reset()
		l.show(readers, helping)
		l.show(readers, helping)
		if b.String() != want {
			t.Errorf("printed\n%s\nwant\n%s", b.String(), want)
		}
	}
	bo := chat.Helper{Kitty: "bo", KittyID: "b1", From: "ana", Task: "count the bills\nall of them", Chat: "c2", Since: at}
	step("  · bo helps ana: count the bills…\n", nil, chat.Helper{Kitty: "leo", Queued: true}, bo)

	r := func(looks, state string) chat.Reader {
		return chat.Reader{Kitty: "ana", Round: 1, Looks: looks, State: state}
	}
	log := []chat.Reader{r(chat.LooksCorrectness, chat.ReaderReading), r(chat.LooksCompleteness, chat.ReaderReading), r(chat.LooksSafety, chat.ReaderWaiting)}
	step("  · 3 readers on ana's answer: what is wrong, what is missing, what could hurt you\n", log, bo)

	log[0].State, log[0].Since, log[0].Until, log[0].Usage = chat.ReaderDone, at, at.Add(4210*time.Millisecond), provider.Usage{Input: 1200, Output: 34}
	log[0].Found = []chat.Finding{{Text: "it is 42"}, {Text: "no source"}}
	log[1].State, log[1].Said = chat.ReaderDone, "It all looks done."
	log[2].State, log[2].Error, log[2].Since, log[2].Until = chat.ReaderFailed, "it gave no answer", at, at.Add(75*time.Second)
	step("  ! what is wrong: 2 findings (4.2s, 1.2k tokens)\n      - it is 42\n      - no source\n"+
		"  ✓ what is missing: nothing found\n      it said: It all looks done.\n"+
		"  ✗ what could hurt you: could not finish: it gave no answer (1m15s)\n", log)

	refute := r(chat.LooksRefute, chat.ReaderReading)
	refute.Checks = 2
	step("  · another reader tries to refute 2 findings\n", append(log, refute))
	refute.State, refute.Fell = chat.ReaderDone, 1
	log[0].Found = []chat.Finding{{Text: "it is 42", Verdict: chat.FindingStands, Why: "the echo says so"}, {Text: "no source", Verdict: chat.FindingFell}}
	log[1].Found = []chat.Finding{{Text: "It is 42", Verdict: chat.FindingStands}, {Text: "one more", Verdict: chat.FindingLeft}}
	step("  ✓ refuting them: 1 of 2 refuted\n      - stands: it is 42\n        because the echo says so\n      - refuted: no source\n      - not passed on: one more\n",
		append(log, refute))

	again := r(chat.LooksSafety, chat.ReaderDone)
	again.Round = 2
	b.Reset()
	l.ended(chat.Turn{})
	l.ended(chat.Turn{Review: &chat.Review{Log: append(log, refute, again)}})
	if want := "  · 1 reader on ana's answer again: what could hurt you\n  ✓ what could hurt you: nothing found\n"; b.String() != want {
		t.Errorf("with the answer: %q", b.String())
	}
}

func TestPrintHelp(t *testing.T) {
	var b bytes.Buffer
	printHelp(&b, []chat.Delegation{{Kitty: "bo"}, {Kitty: "leo", Error: "HTTP 429"}})
	if got := b.String(); !strings.HasPrefix(got, "  [bo helped: done]\n  [leo could not help: the service asks to wait") {
		t.Errorf("%q", got)
	}
	for n, want := range map[int]string{950: "950", 48200: "48.2k", 1_300_000: "1.3M"} {
		if tokens(n) != want {
			t.Errorf("%d is %q", n, tokens(n))
		}
	}
}
