package gateway

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/madkoding/kitties/internal/chat"
)

func (c *fakeChats) SetUltracode(id string, on bool) (*chat.Session, error) {
	s, ok := c.sessions[id]
	if !ok {
		return nil, errors.New("no such chat")
	}
	if s.Exposed {
		return nil, chat.ErrNoUltracode
	}
	s.Ultracode = on
	return s, nil
}

// plainChats are chats of a gateway with no ultracode.
type plainChats struct{ Chats }

func TestUltracodeOfAChat(t *testing.T) {
	s, _, chats := mcpServer(false)
	chats.sessions["c1"] = &chat.Session{ID: "c1"}
	chats.sessions["w1"] = &chat.Session{ID: "w1", Exposed: true}
	auth := func(r *http.Request) { r.Header.Set("Authorization", "Bearer gw-token") }
	put := func(id, body string) (int, string) {
		rec := do(s, "PUT", "/v1/chats/"+id+"/ultracode", body, auth)
		return rec.Code, rec.Body.String()
	}
	if code, body := put("c1", `{"on": true}`); code != 200 || !strings.Contains(body, `"ultracode":true`) || !chats.sessions["c1"].Ultracode {
		t.Fatalf("on: %d %s", code, body)
	}
	if code, body := put("c1", `{"on": false}`); code != 200 || chats.sessions["c1"].Ultracode {
		t.Fatalf("off: %d %s", code, body)
	}
	for id, want := range map[string]int{"nope": http.StatusNotFound, "w1": http.StatusBadRequest} {
		if code, body := put(id, `{"on": true}`); code != want {
			t.Errorf("%s: %d %s", id, code, body)
		}
	}
	if code, _ := put("c1", `on`); code != http.StatusBadRequest {
		t.Errorf("a broken body: %d", code)
	}
	// MCP: on unless told off.
	if text, isErr, _ := tool(t, s, "chat_ultracode", map[string]any{"id": "c1"}); isErr || !strings.Contains(text, `"ultracode": true`) {
		t.Errorf("chat_ultracode: %q", text)
	}
	if text, isErr, _ := tool(t, s, "chat_ultracode", map[string]any{"id": "c1", "on": false}); isErr || !strings.Contains(text, `"ultracode": false`) {
		t.Errorf("chat_ultracode off: %q", text)
	}
	if _, isErr, _ := tool(t, s, "chat_ultracode", map[string]any{"id": "nope"}); !isErr {
		t.Error("no such chat")
	}
	if _, isErr, _ := tool(t, s, "chat_ultracode", map[string]any{"id": "c1", "on": "maybe"}); !isErr {
		t.Error("on is yes or no")
	}
	s.chats = plainChats{chats}
	if code, _ := put("c1", `{"on": true}`); code != http.StatusNotImplemented {
		t.Errorf("a gateway without it: %d", code)
	}
}
