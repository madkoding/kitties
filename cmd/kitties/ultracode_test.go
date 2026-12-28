package main

import (
	"bytes"
	"testing"

	"github.com/madkoding/kitties/internal/chat"
)

func TestPrintReview(t *testing.T) {
	for want, r := range map[string]*chat.Review{
		"": nil,
		"  [ultracode: NOT reviewed, no reader could finish]\n":                        {Missed: true},
		"  [ultracode: 1 findings left open]\n    - no test\n":                         {Readers: 4, Open: []string{"no test"}},
		"  [ultracode: reviewed by 8 readers, but not again after its last changes]\n": {Readers: 8, Late: true},
		"  [ultracode: reviewed by 3 readers]\n":                                       {Readers: 3},
	} {
		var b bytes.Buffer
		printReview(&b, r)
		if b.String() != want {
			t.Errorf("%+v prints %q, want %q", r, b.String(), want)
		}
	}
}
