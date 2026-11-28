package browser

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MCPServerName is the server name agents see; Claude Code exposes the tools as
// mcp__teef-browser__<tool>.
const MCPServerName = "teef-browser"

const mcpInstructions = `This is the Operator-visible browser that Teef manages for you. The Operator can watch it live on the canvas and take over at any time.
- Use these tools for all web browsing and screenshots, even when your task names Playwright, Puppeteer, Selenium or Chrome. Do not install or launch another browser for that work; only the project's own automated test suite may use one.
- screenshot saves a PNG when you pass path (full_page captures the whole page); viewport sets the page size, e.g. 1440x900.
- Call request_help with a clear reason whenever a human is needed: a login or SSO page, CAPTCHA, 2FA or SMS code, payment, consent, or anything you can't or shouldn't do yourself. It waits until the Operator takes over, acts and hands control back, then tells you the current page. Never ask for passwords or codes in chat.
- While the Operator is in control, other browser tools fail; wait for request_help to return.
- When a page opens a popup or new tab, your tools and the live view switch to it; when it closes you are back on the previous page.`

// jobBinding ties an MCP token to the pod whose browser it may drive.
type jobBinding struct {
	jobID, workspaceID, nodeID string
}

// MCPServer serves the browser tools to agent CLIs over MCP Streamable HTTP on loopback.
// Each job gets its own bearer token, which scopes it to its pod's browser session.
type MCPServer struct {
	mgr *Manager

	mu     sync.Mutex
	tokens map[string]jobBinding // token -> job
	byJob  map[string]string     // jobID -> token
	srv    *http.Server
	url    string
}

func NewMCPServer(mgr *Manager) *MCPServer {
	return &MCPServer{mgr: mgr, tokens: make(map[string]jobBinding), byJob: make(map[string]string)}
}

// start listens on a random loopback port. Call with mu held.
func (s *MCPServer) start() error {
	if s.srv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("browser tools listener: %w", err)
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	s.srv = srv
	s.url = "http://" + ln.Addr().String() + "/mcp"
	go func() { _ = srv.Serve(ln) }()
	return nil
}

// Attach registers a job and returns the --mcp-config JSON its CLI should load. A job that
// is relaunched (steering) keeps its token.
func (s *MCPServer) Attach(jobID, workspaceID, nodeID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.start(); err != nil {
		return "", err
	}
	token, ok := s.byJob[jobID]
	if !ok {
		buf := make([]byte, 24)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		token = hex.EncodeToString(buf)
		s.byJob[jobID] = token
	}
	s.tokens[token] = jobBinding{jobID: jobID, workspaceID: workspaceID, nodeID: nodeID}
	cfg := map[string]any{"mcpServers": map[string]any{
		MCPServerName: map[string]any{
			"type":    "http",
			"url":     s.url,
			"headers": map[string]string{"Authorization": "Bearer " + token},
		},
	}}
	raw, err := json.Marshal(cfg)
	return string(raw), err
}

// Detach revokes a finished job's token and closes its pod's browser.
func (s *MCPServer) Detach(jobID string) {
	s.mu.Lock()
	token, ok := s.byJob[jobID]
	b := s.tokens[token]
	delete(s.byJob, jobID)
	delete(s.tokens, token)
	s.mu.Unlock()
	if ok && b.nodeID != "" {
		s.mgr.Close(b.nodeID)
	}
}

// Close stops the listener.
func (s *MCPServer) Close() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

func (s *MCPServer) binding(r *http.Request) (jobBinding, bool) {
	auth := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(auth, "Bearer ")
	if !ok || token == "" {
		return jobBinding{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, b := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			return b, true
		}
	}
	return jobBinding{}, false
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *MCPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	b, ok := s.binding(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent) // session end; nothing to clean up
		return
	default:
		// No server-initiated stream.
		w.Header().Set("Allow", "POST, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Method == "" {
		writeRPC(w, nil, nil, &rpcError{Code: -32700, Message: "expected one JSON-RPC request"})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted) // notification
		return
	}
	result, rerr := s.dispatch(r.Context(), b, req)
	writeRPC(w, req.ID, result, rerr)
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result any, rerr *rpcError) {
	resp := map[string]any{"jsonrpc": "2.0"}
	if len(id) > 0 {
		resp["id"] = id
	} else {
		resp["id"] = nil
	}
	if rerr != nil {
		resp["error"] = rerr
	} else {
		resp["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *MCPServer) dispatch(ctx context.Context, b jobBinding, req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": MCPServerName, "version": "1.0.0"},
			"instructions":    mcpInstructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefs}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid tools/call params"}
		}
		return s.callTool(ctx, b, p.Name, p.Arguments), nil
	}
	return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

var toolDefs = []map[string]any{
	{"name": "navigate", "description": "Open an http(s) URL in your browser and return the page title and URL.",
		"inputSchema": schema(map[string]any{"url": strProp("Absolute http(s) URL")}, "url")},
	{"name": "click", "description": "Click the first visible element matching a CSS selector.",
		"inputSchema": schema(map[string]any{"selector": strProp("CSS selector")}, "selector")},
	{"name": "type", "description": "Type text into the element matching a CSS selector.",
		"inputSchema": schema(map[string]any{
			"selector": strProp("CSS selector of an input or textarea"),
			"text":     strProp("Text to type"),
			"clear":    map[string]any{"type": "boolean", "description": "Clear the field first"},
		}, "selector", "text")},
	{"name": "read", "description": "Read the visible text (default) or the HTML of the page or of one element.",
		"inputSchema": schema(map[string]any{
			"selector": strProp("CSS selector; defaults to the whole page"),
			"format":   map[string]any{"type": "string", "enum": []string{"text", "html"}},
		})},
	{"name": "screenshot", "description": "Capture a PNG screenshot. With path it is saved to that file (absolute .png path) instead of returned; full_page captures the whole page.",
		"inputSchema": schema(map[string]any{
			"path":      strProp("Absolute file path ending in .png to save the screenshot to"),
			"full_page": map[string]any{"type": "boolean", "description": "Capture the whole scrollable page instead of the viewport"},
		})},
	{"name": "viewport", "description": "Set the browser viewport size in CSS pixels (e.g. 1440x900, or 390x844 for a phone).",
		"inputSchema": schema(map[string]any{
			"width":  map[string]any{"type": "integer", "minimum": minViewport, "maximum": maxViewportW},
			"height": map[string]any{"type": "integer", "minimum": minViewport, "maximum": maxViewportH},
		}, "width", "height")},
	{"name": "eval", "description": "Evaluate a JavaScript expression in the page and return its JSON result.",
		"inputSchema": schema(map[string]any{"script": strProp("JavaScript expression")}, "script")},
	{"name": "request_help", "description": "Ask the Operator to act in your browser (login, CAPTCHA, 2FA, payment, consent, or anything a human must do). Blocks until they hand control back, then returns the current page.",
		"inputSchema": schema(map[string]any{
			"reason": strProp("What the Operator needs to do, shown to them"),
			"kind":   map[string]any{"type": "string", "enum": []string{"auth", "captcha", "2fa", "payment", "consent", "other"}},
		}, "reason")},
	{"name": "status", "description": "Report who controls your browser and the current page.",
		"inputSchema": schema(map[string]any{})},
}

type toolArgs struct {
	URL      string `json:"url"`
	Selector string `json:"selector"`
	Text     string `json:"text"`
	Clear    bool   `json:"clear"`
	Format   string `json:"format"`
	Script   string `json:"script"`
	Reason   string `json:"reason"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	FullPage bool   `json:"full_page"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

const (
	minViewport  = 200
	maxViewportW = 3840
	maxViewportH = 2160
)

// saveScreenshot writes a PNG to an absolute .png path and reports its size.
func saveScreenshot(path string, img []byte) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".png") {
		return "", fmt.Errorf("path must be an absolute file path ending in .png, got %q", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create screenshot folder: %w", err)
	}
	if err := os.WriteFile(path, img, 0o644); err != nil {
		return "", fmt.Errorf("save screenshot: %w", err)
	}
	size := ""
	if cfg, err := png.DecodeConfig(bytes.NewReader(img)); err == nil {
		size = fmt.Sprintf(" (%dx%d)", cfg.Width, cfg.Height)
	}
	return fmt.Sprintf("Saved screenshot%s to %s", size, path), nil
}

func textResult(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}

func pageLine(p Page) string {
	if p.URL == "" {
		return "No page is open."
	}
	if p.Title == "" {
		return "Current page: " + p.URL
	}
	return fmt.Sprintf("Current page: %s (%s)", p.Title, p.URL)
}

func (s *MCPServer) callTool(ctx context.Context, b jobBinding, name string, raw json.RawMessage) map[string]any {
	var a toolArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return textResult("invalid arguments: "+err.Error(), true)
		}
	}
	var (
		out string
		img []byte
	)
	do := func(fn func(Driver) error) (Page, error) {
		return s.mgr.AgentDo(ctx, b.workspaceID, b.nodeID, fn)
	}
	var p Page
	var err error
	switch name {
	case "navigate":
		p, err = do(func(d Driver) error { _, e := d.Navigate(ctx, a.URL); return e })
	case "click":
		p, err = do(func(d Driver) error { return d.Click(ctx, a.Selector) })
	case "type":
		p, err = do(func(d Driver) error { return d.Type(ctx, a.Selector, a.Text, a.Clear) })
	case "read":
		p, err = do(func(d Driver) error {
			var e error
			if a.Format == "html" {
				out, e = d.DOM(ctx, a.Selector)
			} else {
				out, e = d.Text(ctx, a.Selector)
			}
			return e
		})
	case "screenshot":
		p, err = do(func(d Driver) error { var e error; img, e = d.Screenshot(ctx, a.FullPage); return e })
		if err == nil && strings.TrimSpace(a.Path) != "" {
			out, err = saveScreenshot(a.Path, img)
			img = nil
		}
	case "viewport":
		if a.Width < minViewport || a.Width > maxViewportW || a.Height < minViewport || a.Height > maxViewportH {
			return textResult(fmt.Sprintf("width must be %d-%d and height %d-%d", minViewport, maxViewportW, minViewport, maxViewportH), true)
		}
		p, err = do(func(d Driver) error { return d.SetViewport(ctx, a.Width, a.Height) })
		if err == nil {
			out = fmt.Sprintf("Viewport set to %dx%d.", a.Width, a.Height)
		}
	case "eval":
		p, err = do(func(d Driver) error {
			v, e := d.Eval(ctx, a.Script)
			out = string(v)
			return e
		})
	case "request_help":
		reason := strings.TrimSpace(a.Reason)
		if k := strings.TrimSpace(a.Kind); k != "" && k != "other" && reason != "" {
			reason = "[" + k + "] " + reason
		}
		p, err = s.mgr.RequestHelp(ctx, b.workspaceID, b.nodeID, reason)
		if err == nil {
			out = "The Operator handed control back."
		}
	case "status":
		st, serr := s.mgr.Status(b.nodeID)
		if errors.Is(serr, ErrNoSession) {
			return textResult("No browser is running yet; navigate opens one.", false)
		}
		p = Page{URL: st.URL, Title: st.Title}
		out = "Browser state: " + st.State
	default:
		return textResult("unknown tool: "+name, true)
	}
	if err != nil {
		return textResult(err.Error()+"\n"+pageLine(p), true)
	}
	msg := pageLine(p)
	if out != "" {
		msg = out + "\n\n" + msg
	}
	res := textResult(msg, false)
	if img != nil {
		res["content"] = []map[string]any{
			{"type": "image", "data": base64.StdEncoding.EncodeToString(img), "mimeType": "image/png"},
			{"type": "text", "text": msg},
		}
	}
	return res
}
