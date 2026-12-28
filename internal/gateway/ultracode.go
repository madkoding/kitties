package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/madkoding/kitties/internal/chat"
	"github.com/madkoding/kitties/internal/mcp"
)

// Ultracoder is what the chats offer to turn ultracode on or off in one (chat/ultracode.go).
type Ultracoder interface {
	SetUltracode(id string, on bool) (*chat.Session, error)
}

var errNoUltracode = errors.New("this gateway has no ultracode")

func (s *Server) setUltracode(id string, on bool) (*chat.Session, error) {
	u, ok := s.chats.(Ultracoder)
	if !ok {
		return nil, errNoUltracode
	}
	return u.SetUltracode(id, on)
}

// handleUltracode turns ultracode on or off in a chat.
func (s *Server) handleUltracode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	sess, err := s.setUltracode(r.PathValue("id"), body.On)
	if errors.Is(err, errNoUltracode) {
		fail(w, http.StatusNotImplemented, err)
		return
	}
	if err != nil {
		fail(w, codeFor(err), err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"chat": sess})
}

// ultracodeTool is the MCP tool that does the same. A message sent through MCP is not the person's
// own words, so the word in chat_send turns nothing on.
func (s *Server) ultracodeTool(schema map[string]any, hints mcp.Annotations) mcp.Tool {
	return mcp.Tool{Name: "chat_ultracode", Description: "Turn ultracode on or off in a chat, only when the person asks for it: its kitties then share each task, and other readers review the answer before it is given. It is slower and spends many more tokens.",
		InputSchema: schema, Annotations: hints,
		Call: func(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
			var a struct {
				ID string `json:"id"`
				On *bool  `json:"on"`
			}
			if err := args(raw, &a); err != nil {
				return mcp.Result{}, err
			}
			sess, err := s.setUltracode(a.ID, a.On == nil || *a.On)
			if err != nil {
				return mcp.Result{}, err
			}
			return jsonResult(map[string]any{"chat": sess.ID, "ultracode": sess.Ultracode})
		}}
}
