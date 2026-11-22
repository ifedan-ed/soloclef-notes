package chat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"git.danvics.com/danvics/soloclef/soloclef_agent/model/modeltest"
	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"
)

// A waiting call's preview is worked out from the call the paused turn
// holds, with its own arguments, for its owner only; nothing runs.
func TestAWaitingCallsPreviewIsOfTheCallTheTurnHolds(t *testing.T) {
	var ran atomic.Int64
	script := modeltest.NewScript(modeltest.Reply{Text: "I will note it.", Calls: call("w1", "write_note", `{"text":"hi"}`)})
	var asked []string
	refuse := false
	a := newApp(t, script, []tool.Tool{notes(tool.Ask, &ran)}, func(s *Service, _ *scripted) {
		s.Previews = func(_ context.Context, userID, name string, args json.RawMessage) (any, bool, error) {
			asked = append(asked, userID+" "+name+" "+string(args))
			if refuse {
				return nil, true, errors.New("that calendar is read-only")
			}
			return map[string]string{"title": "Shopping"}, name == "write_note", nil
		}
	})
	a.rows.mark(ada, "write_note")
	if _, done := a.ask(ada, turnBody); !done {
		t.Fatal("the turn did not pause")
	}
	const path = "/api/v1/threads/1/pending-interrupts/preview"
	got := a.call(ada, http.MethodGet, path+"?call_id=w1", "")
	if got.status != 200 || got.raw != `{"preview":{"title":"Shopping"}}` || len(asked) != 1 || asked[0] != ada+` write_note {"text":"hi"}` {
		t.Fatalf("preview %d %s, asked %v", got.status, got.raw, asked)
	}
	refuse = true
	if got := a.call(ada, http.MethodGet, path+"?call_id=w1", ""); got.raw != `{"refusal":"that calendar is read-only"}` {
		t.Errorf("refusal %s", got.raw)
	}
	// Another call id, another account, or no call id: nothing to preview.
	for _, probe := range []struct{ caller, query string }{{ada, "?call_id=w2"}, {ben, "?call_id=w1"}, {ada, ""}} {
		if got := a.call(probe.caller, http.MethodGet, path+probe.query, ""); got.status != 404 {
			t.Errorf("%s %s: %d %s", probe.caller, probe.query, got.status, got.raw)
		}
	}
	if ran.Load() != 0 || len(asked) != 2 {
		t.Errorf("ran %d, asked %v", ran.Load(), asked)
	}
}
