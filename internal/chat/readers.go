package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/madkoding/kitties/internal/kitty"
	"github.com/madkoding/kitties/internal/provider"
)

// WHAT EACH READER OF AN ULTRACODE REVIEW DOES.
//
// A review that only says how many read cannot be checked by the person who pays for it. So each
// reader is kept as it goes: what it looks for, whether it waits, reads or ended, how long it took,
// what it spent and what it found, and the one that tries to refute leaves its verdict on every
// finding. While the kitty works they are in Session.Readers; its answer keeps them in Review.Log.
//
// What a reader says quotes the work, so it is masked as a gist is before it is kept (shown). The
// kitty that has to fix it gets the finding whole.

// What a reader looks for: one lens each, and the one that tries to prove the findings wrong.
const (
	LooksCorrectness  = "correctness"
	LooksCompleteness = "completeness"
	LooksSafety       = "safety"
	LooksRefute       = "refute"
)

// How a reader is doing.
const (
	ReaderWaiting = "waiting" // its turn has not come: as many read at once as hand-overs
	ReaderReading = "reading"
	ReaderDone    = "done"
	ReaderFailed  = "failed" // it gave no answer: Error says why
)

// What became of a finding; empty while nobody tried to refute it.
const (
	FindingStands = "stands" // it went back to the kitty
	FindingFell   = "fell"   // proved wrong: it was dropped
	FindingLeft   = "left"   // over maxFindings: it went no further
)

// Finding is one thing a reader found, as the person sees it.
type Finding struct {
	Text    string `json:"text"`
	Verdict string `json:"verdict,omitempty"`
	// Why is what the reader that tried to refute it said.
	Why string `json:"why,omitempty"`
}

// Reader is one reader of a review.
type Reader struct {
	Kitty string `json:"kitty"` // whose answer it reads
	Round int    `json:"round"` // which review of the answer, from 1
	Looks string `json:"looks"`
	State string `json:"state"`
	// Since and Until are when it started and ended reading.
	Since time.Time `json:"since,omitzero"`
	Until time.Time `json:"until,omitzero"`
	// Usage is what it spent, as the provider counted it; none when it did not say.
	Usage provider.Usage `json:"usage,omitzero"`
	Found []Finding      `json:"found,omitempty"`
	// Checks is how many findings the one that refutes was given, and Fell how many it proved wrong.
	Checks int `json:"checks,omitempty"`
	Fell   int `json:"fell,omitempty"`
	// Said is what one that reported nothing answered, when it was more than "NONE".
	Said  string `json:"said,omitempty"`
	Error string `json:"error,omitempty"`
}

// Ended reports whether the reader is over, well or not.
func (r Reader) Ended() bool { return r.State == ReaderDone || r.State == ReaderFailed }

// Same reports whether two are the same reader at two moments.
func (r Reader) Same(o Reader) bool {
	return r.Kitty == o.Kitty && r.Round == o.Round && r.Looks == o.Looks
}

// errSilent is a reader whose model answered with no words.
var errSilent = errors.New("it gave no answer")

// errSpent is a reader that came when the kitty had no tokens left.
var errSpent = errors.New("the kitty's tokens for today are spent")

// addReaders puts readers of this round in the answer's log, waiting, and returns the place of the
// first.
func (s *Service) addReaders(id string, k *kitty.Kitty, u *ultra, checks int, looks ...string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := len(u.log)
	for _, l := range looks {
		u.log = append(u.log, Reader{Kitty: k.Name, Round: u.rounds, Looks: l, State: ReaderWaiting, Checks: checks})
	}
	s.showReadersLocked(id, u)
	return first
}

// setReader changes one reader of the answer's log and shows it. fn never writes into Found, which
// whoever got the chat may be reading: it puts another in its place.
func (s *Service) setReader(id string, u *ultra, i int, fn func(*Reader)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&u.log[i])
	s.showReadersLocked(id, u)
}

// showReadersLocked puts the readers of an answer in its chat and tells the watchers, as for a
// helper: they live there only while the kitty works. The caller holds the lock.
func (s *Service) showReadersLocked(id string, u *ultra) {
	sess, ok := s.sessions[id]
	if !ok {
		return
	}
	sess.Readers, sess.Reviewing = slices.Clone(u.log), 0
	for _, r := range u.log {
		if !r.Ended() {
			sess.Reviewing++
		}
	}
	s.emitLocked(Event{Type: "helping", Session: id, Index: -1})
}

// dropReaders takes the readers off a chat whose task ended: its turn keeps them.
func (s *Service) dropReaders(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok && len(sess.Readers) > 0 {
		sess.Readers, sess.Reviewing = nil, 0
		s.emitLocked(Event{Type: "helping", Session: id, Index: -1})
	}
}

// look has reader i of the log go over the work, and returns what it said ("" when it could not
// answer). told has the log say what came of its words, with the lock held.
func (s *Service) look(ctx context.Context, id string, k *kitty.Kitty, brain provider.Client, u *ultra, i int, system, text string, told func(r *Reader, said string)) string {
	s.setReader(id, u, i, func(r *Reader) { r.State, r.Since = ReaderReading, s.now() })
	reply, err := s.freshEyes(ctx, k, brain, u, system, text)
	said := strings.TrimSpace(reply.Content)
	if err == nil && said == "" {
		err = errSilent
	}
	s.setReader(id, u, i, func(r *Reader) {
		r.Until, r.Usage = s.now(), reply.Usage
		if err != nil {
			r.State, r.Error = ReaderFailed, shown(Plain(err.Error()), 300)
		} else {
			r.State = ReaderDone
		}
		told(r, said)
	})
	return said
}

// judge writes in the log what became of the findings of the last review: which stood or fell, by
// their number in found, and which never went on. The caller holds the lock.
func (u *ultra) judge(found []string, verdicts map[int]ruling) {
	place := map[string]int{}
	for i, f := range found {
		place[strings.ToLower(f)] = i + 1
	}
	for i, mine := range u.raw {
		list := slices.Clone(u.log[u.first+i].Found)
		for j := range list {
			n, went := place[strings.ToLower(mine[j])]
			switch v := verdicts[n]; {
			case !went:
				list[j].Verdict = FindingLeft
			case v.fell:
				list[j].Verdict, list[j].Why = FindingFell, shown(v.why, 300)
			default:
				list[j].Verdict, list[j].Why = FindingStands, shown(v.why, 300)
			}
		}
		u.log[u.first+i].Found = list
	}
}

// longNumber is the digits from which a number a reader quotes is masked: cards, phones and accounts
// are, and an amount in pesos is not, since what is wrong is often a figure.
const longNumber = 9

// shown is something a reader said as the person sees it: on one line, with secrets and personal
// details masked, without control characters, and at most n characters.
func shown(text string, n int) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	return clipRunes(redact(text, longNumber), n)
}

// nothing reports whether a reader's words are the "NONE" it was asked for.
func nothing(said string) bool {
	return strings.EqualFold(strings.TrimFunc(said, func(r rune) bool { return !unicode.IsLetter(r) }), "none")
}
