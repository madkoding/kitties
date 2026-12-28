package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Autonomy tunes how long a kitty keeps at a task on its own before it needs the person.
//
//	autonomy:
//	  follow_ups: 10m 30m 2h   # waits before a goal that did not finish runs again; "off": never
//	  brain_wait: 30m          # how long a task waits for a model that is down; "off": not at all
//	  stand_ins: 3             # tasks a day a kitty without a backup hands to a free one; "off": none
//	  lead_limits: ask         # the lead's changes of the others' limits wait for a yes; auto (default): they don't
//	  parallel_handovers: 4    # hand-overs of one reply that run at the same time (1 to 16); "off": one at a time
//	  lead_summary: "18:00"    # the lead sums its Reports thread up every day at this time; empty: never
//	  handover_keep: 72h       # how long a thread between two kitties stays after its hand-over ended; "off": always
//	  ultracode: on            # new chats start with ultracode: the work is shared and reviewed, for many more tokens; off (default)
//
// Empty takes the defaults.
type Autonomy struct {
	FollowUps string `yaml:"follow_ups" json:"follow_ups"`
	BrainWait string `yaml:"brain_wait" json:"brain_wait"`
	StandIns  string `yaml:"stand_ins" json:"stand_ins"`
	// LeadLimits is auto (the default: the lead kitty changes the others' limits per task by
	// itself) or ask (each change waits for the person's yes).
	LeadLimits string `yaml:"lead_limits" json:"lead_limits,omitempty"`
	// ParallelHandOvers is how many hand-overs of one reply run at the same time (empty: the
	// default; off: one at a time).
	ParallelHandOvers string `yaml:"parallel_handovers" json:"parallel_handovers,omitempty"`
	// LeadSummary is the time of day (HH:MM) the lead kitty sums its Reports thread up for the
	// person; empty never.
	LeadSummary string `yaml:"lead_summary" json:"lead_summary,omitempty"`
	// HandOverKeep is how long the thread between two kitties stays after its hand-over ended
	// (the answer stays in the chat that asked); empty: the default; off: they all stay.
	HandOverKeep string `yaml:"handover_keep" json:"handover_keep,omitempty"`
	// Ultracode is whether new chats start with ultracode (chat/ultracode.go): on, or off (the
	// default). Each chat turns it on or off for itself.
	Ultracode string `yaml:"ultracode" json:"ultracode,omitempty"`
}

// UltracodeOn reports whether new chats start with ultracode.
func (a Autonomy) UltracodeOn() bool {
	s := strings.ToLower(strings.TrimSpace(a.Ultracode))
	return s == "on" || s == "true"
}

// maxKeep is the longest a hand-over thread may be set to stay: 90 days.
const maxKeep = 90 * 24 * time.Hour

// HandOverKeepOr is how long a hand-over thread stays after it ended: def when unset, zero
// (always) when off.
func (a Autonomy) HandOverKeepOr(def time.Duration) time.Duration {
	d, _ := a.handOverKeep(def)
	return d
}

func (a Autonomy) handOverKeep(def time.Duration) (time.Duration, error) {
	switch s := strings.TrimSpace(a.HandOverKeep); {
	case s == "":
		return def, nil
	case off(s):
		return 0, nil
	default:
		d, err := time.ParseDuration(s)
		if err != nil || d < time.Hour || d > maxKeep {
			return def, fmt.Errorf("autonomy.handover_keep: %q is not a time between 1h and 2160h (say e.g. 72h, or off to keep them)", s)
		}
		return d, nil
	}
}

// MaxParallel is the most hand-overs of one reply that run at the same time.
const MaxParallel = 16

// ParallelOr is how many hand-overs of one reply run at the same time: def when unset, one when off.
func (a Autonomy) ParallelOr(def int) int {
	n, _ := a.parallel(def)
	return n
}

func (a Autonomy) parallel(def int) (int, error) {
	switch s := strings.TrimSpace(a.ParallelHandOvers); {
	case s == "":
		return def, nil
	case off(s):
		return 1, nil
	default:
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxParallel {
			return def, fmt.Errorf("autonomy.parallel_handovers: %q is not a number between 1 and %d (or off)", s, MaxParallel)
		}
		return n, nil
	}
}

// LeadSummaryAt is the time of day the lead sums its reports up; ok false when it does not.
func (a Autonomy) LeadSummaryAt() (hour, minute int, ok bool) {
	s := strings.TrimSpace(a.LeadSummary)
	if s == "" || off(s) {
		return 0, 0, false
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// LeadLimitsAsk reports whether the lead's changes of limits wait for the person.
func (a Autonomy) LeadLimitsAsk() bool {
	return strings.EqualFold(strings.TrimSpace(a.LeadLimits), "ask")
}

// maxWait is the longest single wait either setting takes.
const maxWait = 7 * 24 * time.Hour

// off reports whether a setting turns its feature off.
func off(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "off" || s == "0" || s == "none"
}

// Validate checks both settings.
func (a Autonomy) Validate() error {
	if _, err := a.followUps(nil); err != nil {
		return err
	}
	if _, err := a.brainWait(0); err != nil {
		return err
	}
	if _, err := a.standIns(0); err != nil {
		return err
	}
	if _, err := a.parallel(0); err != nil {
		return err
	}
	if _, err := a.handOverKeep(0); err != nil {
		return err
	}
	if s := strings.TrimSpace(a.LeadSummary); s != "" && !off(s) {
		if _, err := time.Parse("15:04", s); err != nil {
			return fmt.Errorf("autonomy.lead_summary: %q is not a time of day like 18:00 (or empty)", s)
		}
	}
	if s := strings.ToLower(strings.TrimSpace(a.Ultracode)); s != "" && s != "false" && !off(s) && !a.UltracodeOn() {
		return fmt.Errorf("autonomy.ultracode: %q is not on or off", a.Ultracode)
	}
	switch strings.ToLower(strings.TrimSpace(a.LeadLimits)) {
	case "", "auto", "ask":
		return nil
	}
	return fmt.Errorf("autonomy.lead_limits: %q is not auto or ask", a.LeadLimits)
}

// StandInsOr is how many tasks a day a kitty without a backup hands to a free kitty: def when
// unset, zero when off.
func (a Autonomy) StandInsOr(def int) int {
	n, _ := a.standIns(def)
	return n
}

func (a Autonomy) standIns(def int) (int, error) {
	switch s := strings.TrimSpace(a.StandIns); {
	case s == "":
		return def, nil
	case off(s):
		return 0, nil
	default:
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			return def, fmt.Errorf("autonomy.stand_ins: %q is not a number between 1 and 100 (or off)", s)
		}
		return n, nil
	}
}

// FollowUpWaits are the waits before the follow-ups of a goal that did not finish: def when
// none are set, nothing when they are off.
func (a Autonomy) FollowUpWaits(def []time.Duration) []time.Duration {
	w, _ := a.followUps(def)
	return w
}

// BrainWaitOr is how long a task waits for a model that is down: def when unset, zero when off.
func (a Autonomy) BrainWaitOr(def time.Duration) time.Duration {
	w, _ := a.brainWait(def)
	return w
}

func (a Autonomy) followUps(def []time.Duration) ([]time.Duration, error) {
	switch s := strings.TrimSpace(a.FollowUps); {
	case s == "":
		return def, nil
	case off(s):
		return []time.Duration{}, nil
	}
	var out []time.Duration
	for _, f := range strings.FieldsFunc(a.FollowUps, func(r rune) bool { return r == ' ' || r == ',' }) {
		d, err := time.ParseDuration(f)
		if err != nil || d < time.Minute || d > maxWait {
			return def, fmt.Errorf("autonomy.follow_ups: %q is not a wait between 1m and 168h (say e.g. \"10m 30m 2h\", or off)", f)
		}
		out = append(out, d)
	}
	if len(out) > 10 {
		return def, fmt.Errorf("autonomy.follow_ups: %d follow-ups, 10 at most", len(out))
	}
	return out, nil
}

func (a Autonomy) brainWait(def time.Duration) (time.Duration, error) {
	switch s := strings.TrimSpace(a.BrainWait); {
	case s == "":
		return def, nil
	case off(s):
		return 0, nil
	default:
		d, err := time.ParseDuration(s)
		if err != nil || d < time.Minute || d > maxWait {
			return def, fmt.Errorf("autonomy.brain_wait: %q is not a wait between 1m and 168h (say e.g. 30m, or off)", s)
		}
		return d, nil
	}
}
