package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// The UI's "Reset workspace" button calls the scoped route; it must clear only that workspace.
func TestScopedResetLeavesOtherWorkspacesIntact(t *testing.T) {
	f := newIsoFixture(t)
	before, _ := f.st.GetBoard(f.wsB)
	beforeJSON, _ := json.Marshal(before)

	rr := doReq(f.h, http.MethodPost, "/api/workspaces/"+f.wsA+"/reset-presets", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("scoped reset: %d %s", rr.Code, rr.Body.String())
	}
	if body := rr.Body.String(); strings.Contains(body, "SECRET-B") || strings.Contains(body, "PUBLIC-A") {
		t.Fatalf("scoped reset response carries board content: %s", body)
	}

	a, ok := f.st.GetBoard(f.wsA)
	if !ok || a.Name != "Iso A" || len(a.Nodes) != 0 || len(a.InboxItems) != 0 || len(a.Attachments) != 0 {
		t.Fatalf("workspace A not reset in place: %+v", a)
	}
	after, ok := f.st.GetBoard(f.wsB)
	afterJSON, _ := json.Marshal(after)
	if !ok || string(beforeJSON) != string(afterJSON) {
		t.Fatalf("workspace B changed by A's reset")
	}

	if rr := doReq(f.h, http.MethodPost, "/api/workspaces/ws-missing/reset-presets", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("reset of unknown workspace: want 404, got %d", rr.Code)
	}
}
