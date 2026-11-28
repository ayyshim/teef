package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestBrowserRoutes(t *testing.T) {
	_, h, wsID := newAttachmentServer(t)
	base := "/api/workspaces/" + wsID + "/browser"

	if rr := doReq(h, http.MethodGet, base, nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"sessions":[]`) {
		t.Fatalf("list = %d %s", rr.Code, rr.Body.String())
	}
	for _, action := range []string{"takeover", "handback"} {
		if rr := doReq(h, http.MethodPost, base+"/pod-x/"+action, nil); rr.Code != http.StatusNotFound {
			t.Fatalf("%s without a session = %d, want 404", action, rr.Code)
		}
	}
	if rr := doReq(h, http.MethodPost, base+"/pod-x/input", map[string]any{"kind": "key", "action": "down", "key": "a"}); rr.Code != http.StatusNotFound {
		t.Fatalf("input without a session = %d, want 404", rr.Code)
	}
}
