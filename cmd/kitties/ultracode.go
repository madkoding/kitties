package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/madkoding/kitties/internal/chat"
)

// ultracodeOn is what the terminal says while a chat has ultracode on.
const ultracodeOn = "ultracode is on in this chat: the kitties share each task and other readers review the answer before you get it. " +
	"It is slower and spends many more tokens. /ultracode off turns it off."

// ultracodeLine handles "/ultracode", "/ultracode on" and "/ultracode off", and reports whether the
// line was one. With a task after it, it is a message like any other.
func (a *app) ultracodeLine(id, line string) bool {
	fields := strings.Fields(strings.ToLower(line))
	if len(fields) == 0 || fields[0] != "/ultracode" || len(fields) > 2 {
		return false
	}
	on := true
	switch {
	case len(fields) == 1:
		if sess, err := a.chats.Get(id); err == nil {
			on = !sess.Ultracode
		}
	case fields[1] == "off":
		on = false
	case fields[1] != "on":
		return false
	}
	if _, err := a.chats.SetUltracode(id, on); err != nil {
		fmt.Fprintf(a.err, "kitties: %v\n", err)
		return true
	}
	if on {
		fmt.Fprintln(a.out, ultracodeOn)
	} else {
		fmt.Fprintln(a.out, "ultracode is off in this chat")
	}
	return true
}

// printReview says how the reviews of an answer went, nothing when there was none.
func printReview(w io.Writer, r *chat.Review) {
	switch {
	case r == nil:
	case r.Missed:
		fmt.Fprintln(w, "  [ultracode: NOT reviewed, no reader could finish]")
	case len(r.Open) > 0:
		fmt.Fprintf(w, "  [ultracode: %d findings left open]\n", len(r.Open))
		for _, f := range r.Open {
			fmt.Fprintf(w, "    - %s\n", f)
		}
	case r.Late:
		fmt.Fprintf(w, "  [ultracode: reviewed by %d readers, but not again after its last changes]\n", r.Readers)
	default:
		fmt.Fprintf(w, "  [ultracode: reviewed by %d readers]\n", r.Readers)
	}
}
