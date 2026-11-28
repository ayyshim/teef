package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayyshim/teef/backend/internal/mcpserve"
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

// MCPServer serves the browser tools to agent CLIs. Each job's token scopes it to its pod's
// browser session.
type MCPServer struct {
	*mcpserve.Server
	mgr *Manager
}

func NewMCPServer(mgr *Manager) *MCPServer {
	s := &MCPServer{mgr: mgr}
	s.Server = mcpserve.New(MCPServerName, s)
	return s
}

// Detach revokes a finished job's token and closes its pod's browser.
func (s *MCPServer) Detach(jobID string) {
	if b, ok := s.Server.Detach(jobID); ok && b.NodeID != "" {
		s.mgr.Close(b.NodeID)
	}
}

func (s *MCPServer) Instructions() string    { return mcpInstructions }
func (s *MCPServer) Tools() []map[string]any { return toolDefs }

var (
	schema  = mcpserve.Schema
	strProp = mcpserve.StrProp
)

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

var textResult = mcpserve.TextResult

func pageLine(p Page) string {
	if p.URL == "" {
		return "No page is open."
	}
	if p.Title == "" {
		return "Current page: " + p.URL
	}
	return fmt.Sprintf("Current page: %s (%s)", p.Title, p.URL)
}

// Call runs one browser tool for the pod bound to the request.
func (s *MCPServer) Call(ctx context.Context, b mcpserve.Binding, name string, raw json.RawMessage) map[string]any {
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
		return s.mgr.AgentDo(ctx, b.WorkspaceID, b.NodeID, fn)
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
		p, err = s.mgr.RequestHelp(ctx, b.WorkspaceID, b.NodeID, reason)
		if err == nil {
			out = "The Operator handed control back."
		}
	case "status":
		st, serr := s.mgr.Status(b.NodeID)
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
