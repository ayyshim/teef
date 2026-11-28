package browser

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func mcpCall(t *testing.T, url, token, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	_ = json.Unmarshal(buf.Bytes(), &out)
	return resp.StatusCode, out
}

func attachTest(t *testing.T) (*MCPServer, string, string) {
	t.Helper()
	m, _, _ := newTestManager(t, ManagerConfig{})
	s := NewMCPServer(m)
	t.Cleanup(s.Close)
	raw, err := s.Attach("job-1", "ws-1", "pod-1")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	srv := cfg.MCPServers[MCPServerName]
	if srv.Type != "http" || !strings.HasPrefix(srv.URL, "http://127.0.0.1:") {
		t.Fatalf("mcp config = %s", raw)
	}
	return s, srv.URL, strings.TrimPrefix(srv.Headers["Authorization"], "Bearer ")
}

func TestMCPServerProtocolAndAuth(t *testing.T) {
	s, url, token := attachTest(t)

	if code, _ := mcpCall(t, url, "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", code)
	}
	if code, _ := mcpCall(t, url, "wrong", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); code != http.StatusUnauthorized {
		t.Fatalf("bad token = %d, want 401", code)
	}

	_, init := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	res := init["result"].(map[string]any)
	if res["protocolVersion"] != "2025-06-18" || !strings.Contains(res["instructions"].(string), "request_help") {
		t.Fatalf("initialize = %v", res)
	}
	if code, _ := mcpCall(t, url, token, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != http.StatusAccepted {
		t.Fatalf("notification = %d, want 202", code)
	}

	_, list := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	names := map[string]bool{}
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) {
		names[tool.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"navigate", "click", "type", "read", "screenshot", "eval", "request_help", "status"} {
		if !names[want] {
			t.Fatalf("tools/list missing %q: %v", want, names)
		}
	}

	_, nav := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://example.com/"}}}`)
	navRes := nav["result"].(map[string]any)
	text := navRes["content"].([]any)[0].(map[string]any)["text"].(string)
	if navRes["isError"] != false || !strings.Contains(text, "https://example.com/") {
		t.Fatalf("navigate result = %v", navRes)
	}
	_, bad := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"file:///etc/passwd"}}}`)
	if bad["result"].(map[string]any)["isError"] != true {
		t.Fatalf("file: url not reported as a tool error: %v", bad)
	}
	_, shot := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"screenshot"}}`)
	if first := shot["result"].(map[string]any)["content"].([]any)[0].(map[string]any); first["type"] != "image" || first["mimeType"] != "image/png" {
		t.Fatalf("screenshot content = %v", first)
	}
	_, unknown := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":6,"method":"nope"}`)
	if unknown["error"] == nil {
		t.Fatalf("unknown method = %v, want JSON-RPC error", unknown)
	}

	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %v, %v; want 405", resp, err)
	}

	s.Detach("job-1")
	if code, _ := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":7,"method":"ping"}`); code != http.StatusUnauthorized {
		t.Fatalf("token after detach = %d, want 401", code)
	}
	if _, err := s.mgr.Status("pod-1"); err == nil {
		t.Fatal("detach left the pod's browser running")
	}
}

func TestMCPAttachKeepsTokenAcrossRelaunch(t *testing.T) {
	m, _, _ := newTestManager(t, ManagerConfig{})
	s := NewMCPServer(m)
	t.Cleanup(s.Close)
	a, _ := s.Attach("job-1", "ws-1", "pod-1")
	b, _ := s.Attach("job-1", "ws-1", "pod-1")
	if a != b {
		t.Fatal("a relaunched job got a new token")
	}
	c, _ := s.Attach("job-2", "ws-1", "pod-2")
	if c == a {
		t.Fatal("two jobs share a token")
	}
}

func TestMCPScreenshotToFileAndViewport(t *testing.T) {
	_, url, token := attachTest(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "shots", "01-login.png")

	_, res := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"screenshot","arguments":{"path":`+strconv.Quote(path)+`,"full_page":true}}}`)
	r := res["result"].(map[string]any)
	content := r["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	if r["isError"] != false || len(content) != 1 || !strings.Contains(text, "Saved screenshot (2x1) to "+path) {
		t.Fatalf("screenshot to file = %v", r)
	}
	if raw, err := os.ReadFile(path); err != nil || !bytes.HasPrefix(raw, []byte("\x89PNG")) {
		t.Fatalf("saved file: %d bytes, %v", len(raw), err)
	}
	_, rel := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"screenshot","arguments":{"path":"shots/x.png"}}}`)
	if rel["result"].(map[string]any)["isError"] != true {
		t.Fatalf("relative path accepted: %v", rel)
	}

	_, vp := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"viewport","arguments":{"width":1440,"height":900}}}`)
	if r := vp["result"].(map[string]any); r["isError"] != false {
		t.Fatalf("viewport = %v", r)
	}
	_, bad := mcpCall(t, url, token, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"viewport","arguments":{"width":10,"height":900}}}`)
	if bad["result"].(map[string]any)["isError"] != true {
		t.Fatalf("tiny viewport accepted: %v", bad)
	}
}
