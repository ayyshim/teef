// Package mcpserve serves a set of tools to agent CLIs over MCP Streamable HTTP on loopback.
// Each job gets its own bearer token, which scopes its calls to that job's pod.
package mcpserve

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Binding ties a bearer token to the job and pod whose tools it may use.
type Binding struct {
	JobID, WorkspaceID, NodeID string
}

// Toolset is what one server offers.
type Toolset interface {
	// Instructions is shown to the agent when it connects.
	Instructions() string
	// Tools lists the tool definitions (name, description, inputSchema).
	Tools() []map[string]any
	// Call runs one tool for the job bound to the request and returns an MCP tool result.
	Call(ctx context.Context, b Binding, name string, args json.RawMessage) map[string]any
}

// Server is one named MCP server. It listens on a random loopback port once a job attaches.
type Server struct {
	name  string
	tools Toolset

	mu     sync.Mutex
	tokens map[string]Binding // token -> job
	byJob  map[string]string  // jobID -> token
	srv    *http.Server
	url    string
}

// New returns a server that agents see under name (Claude Code exposes its tools as
// mcp__<name>__<tool>).
func New(name string, tools Toolset) *Server {
	return &Server{name: name, tools: tools, tokens: make(map[string]Binding), byJob: make(map[string]string)}
}

// Name is the server name agents see.
func (s *Server) Name() string { return s.name }

// start listens on a random loopback port. Call with mu held.
func (s *Server) start() error {
	if s.srv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("%s tools listener: %w", s.name, err)
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	s.srv = srv
	s.url = "http://" + ln.Addr().String() + "/mcp"
	go func() { _ = srv.Serve(ln) }()
	return nil
}

// Attach registers a job and returns the --mcp-config JSON its CLI should load. A job that
// is relaunched (steering) keeps its token.
func (s *Server) Attach(jobID, workspaceID, nodeID string) (string, error) {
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
	s.tokens[token] = Binding{JobID: jobID, WorkspaceID: workspaceID, NodeID: nodeID}
	cfg := map[string]any{"mcpServers": map[string]any{
		s.name: map[string]any{
			"type":    "http",
			"url":     s.url,
			"headers": map[string]string{"Authorization": "Bearer " + token},
		},
	}}
	raw, err := json.Marshal(cfg)
	return string(raw), err
}

// Detach revokes a finished job's token and reports what it was bound to.
func (s *Server) Detach(jobID string) (Binding, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.byJob[jobID]
	b := s.tokens[token]
	delete(s.byJob, jobID)
	delete(s.tokens, token)
	return b, ok
}

// Close stops the listener.
func (s *Server) Close() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

func (s *Server) binding(r *http.Request) (Binding, bool) {
	auth := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(auth, "Bearer ")
	if !ok || token == "" {
		return Binding{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, b := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			return b, true
		}
	}
	return Binding{}, false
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

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) dispatch(ctx context.Context, b Binding, req rpcRequest) (any, *rpcError) {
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
			"serverInfo":      map[string]any{"name": s.name, "version": "1.0.0"},
			"instructions":    s.tools.Instructions(),
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools.Tools()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid tools/call params"}
		}
		return s.tools.Call(ctx, b, p.Name, p.Arguments), nil
	}
	return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
}

// Schema builds an object input schema.
func Schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// StrProp is a string property with a description.
func StrProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// TextResult is a tool result with one text block.
func TextResult(text string, isErr bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isErr,
	}
}
