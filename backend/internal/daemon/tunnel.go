package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/browser"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/gorilla/websocket"
)

type Tunnel struct {
	cfgMu    sync.RWMutex
	cfg      *Config
	cfgPath  string
	lastMod  time.Time
	models   map[string][]string
	sandbox  *Sandbox
	adapters []CLIAdapter
	runner   *Runner
	browser  *browser.Runtime // nil when TEEF_BROWSER=off
	inputs   chan browserInput

	writeMu sync.Mutex
	conn    *websocket.Conn
}

func NewTunnel(cfg *Config, cfgPath string, adapters []CLIAdapter) (*Tunnel, error) {
	roots := make([]string, 0, len(cfg.SharedDirs))
	for _, d := range cfg.SharedDirs {
		roots = append(roots, d.Path)
	}
	sb, err := NewSandbox(roots)
	if err != nil {
		return nil, err
	}
	var mod time.Time
	if cfgPath != "" {
		if info, err := os.Stat(cfgPath); err == nil {
			mod = info.ModTime()
		}
	}
	t := &Tunnel{
		cfg:      cfg,
		cfgPath:  cfgPath,
		lastMod:  mod,
		sandbox:  sb,
		adapters: adapters,
	}
	t.runner = NewRunner(cfg.DeviceID, sb, adapters, t.sendFrame)
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("TEEF_BROWSER")), "off") {
		t.browser = browser.NewRuntime(BrowserDataDir(cfgPath), t.emitBrowser)
		t.runner.SetBrowserTools(t.browser.MCP)
		t.inputs = make(chan browserInput, 256)
		go t.relayInputs()
	}
	return t, nil
}

type browserInput struct {
	nodeID string
	ev     protocol.BrowserInput
}

// BrowserDataDir keeps the managed Chromium and its profiles next to device.json.
func BrowserDataDir(cfgPath string) string {
	if cfgPath == "" {
		cfgPath = DefaultConfigPath()
	}
	return filepath.Join(filepath.Dir(cfgPath), "browser")
}

func (t *Tunnel) emitBrowser(frameType, workspaceID, nodeID string, payload any) {
	t.cfgMu.RLock()
	devID := t.cfg.DeviceID
	t.cfgMu.RUnlock()
	if f, err := protocol.NewDeviceFrame(frameType, devID, "", workspaceID, nodeID, payload); err == nil {
		t.sendFrame(f)
	}
}

// relayInputs applies operator input in arrival order, off the tunnel's read loop.
func (t *Tunnel) relayInputs() {
	for in := range t.inputs {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := t.browser.Manager.Input(ctx, in.nodeID, in.ev); err != nil {
			log.Printf("[teefd] browser input for %s: %v", in.nodeID, err)
		}
		cancel()
	}
}

func (t *Tunnel) browserControl(nodeID string, p protocol.BrowserControlPayload) protocol.BrowserControlResPayload {
	if t.browser == nil {
		return protocol.BrowserControlResPayload{Error: "the managed browser is turned off on this device (TEEF_BROWSER=off)"}
	}
	st, err := t.browser.Manager.Control(nodeID, p.Action)
	res := protocol.BrowserControlResPayload{}
	if !errors.Is(err, browser.ErrNoSession) {
		res.Status = &st
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

// shutdown stops every job and browser when the daemon exits.
func (t *Tunnel) shutdown() {
	t.runner.CancelAll("daemon shutdown")
	if t.browser != nil {
		t.browser.Close()
	}
}

// ReloadConfig reloads device.json from disk, updates sandbox roots, and pushes an immediate heartbeat.
func (t *Tunnel) ReloadConfig() {
	if t.cfgPath == "" {
		return
	}
	next, err := LoadConfig(t.cfgPath)
	if err != nil {
		return
	}
	var mod time.Time
	if info, err := os.Stat(t.cfgPath); err == nil {
		mod = info.ModTime()
	}
	roots := make([]string, 0, len(next.SharedDirs))
	for _, d := range next.SharedDirs {
		roots = append(roots, d.Path)
	}
	t.sandbox.SetRoots(roots)

	t.cfgMu.Lock()
	t.cfg = next
	t.lastMod = mod
	t.cfgMu.Unlock()

	log.Printf("[teefd] reloaded config (%d shared folder(s)) — syncing with Hub", len(next.SharedDirs))
	t.sendHello(protocol.FrameDeviceHeartbeat)
}

func (t *Tunnel) sendFrame(frame protocol.DeviceFrame) {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	if t.conn == nil {
		return
	}
	_ = t.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := t.conn.WriteJSON(frame); err != nil {
		log.Printf("[teefd] write frame error: %v", err)
	}
}

func (t *Tunnel) closeGracefully() {
	t.writeMu.Lock()
	c := t.conn
	t.conn = nil
	if c != nil {
		_ = c.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "teefd stopping"),
			time.Now().Add(2*time.Second),
		)
		_ = c.Close()
	}
	t.writeMu.Unlock()
}

func hubWSURL(hubHTTP string) (string, error) {
	u, err := url.Parse(strings.TrimRight(hubHTTP, "/"))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	}
	u.Path = "/ws/device"
	return u.String(), nil
}

// Run maintains a persistent auto-reconnecting tunnel to the Teef Hub.
func (t *Tunnel) Run(ctx context.Context) error {
	t.cfgMu.RLock()
	hubURL := t.cfg.HubURL
	t.cfgMu.RUnlock()

	wsEndpoint, err := hubWSURL(hubURL)
	if err != nil {
		return fmt.Errorf("invalid hub url: %w", err)
	}

	// Probe installed CLI models once in the background and push when ready
	go func() {
		detected := DetectInstalledModels(ctx, t.adapters)
		if len(detected) > 0 {
			t.cfgMu.Lock()
			t.models = detected
			t.cfgMu.Unlock()
			t.sendHello(protocol.FrameDeviceHeartbeat)
		}
	}()

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			t.shutdown()
			return nil
		}
		connectedAt := time.Now()
		err := t.connectAndServe(ctx, wsEndpoint)
		if ctx.Err() != nil {
			t.shutdown()
			return nil
		}
		if time.Since(connectedAt) > 10*time.Second {
			backoff = time.Second
		}
		log.Printf("[teefd] tunnel disconnected (%v); reconnecting in %v...", err, backoff)
		select {
		case <-ctx.Done():
			t.shutdown()
			return nil
		case <-time.After(backoff):
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (t *Tunnel) connectAndServe(ctx context.Context, wsEndpoint string) error {
	t.cfgMu.RLock()
	token := t.cfg.DeviceToken
	devName := t.cfg.DeviceName
	devID := t.cfg.DeviceID
	t.cfgMu.RUnlock()

	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsEndpoint, headers)
	if err != nil {
		return err
	}

	t.writeMu.Lock()
	t.conn = conn
	t.writeMu.Unlock()
	defer t.closeGracefully()

	log.Printf("[teefd] connected to Hub at %s as %s (%s)", wsEndpoint, devName, devID)
	t.sendHello(protocol.FrameDeviceHello)
	if t.browser != nil {
		// A restarted hub forgets sessions; tell it about the ones still open here.
		t.browser.Manager.ReportAll()
	}

	hbDone := make(chan struct{})
	go func() {
		hbTicker := time.NewTicker(30 * time.Second)
		cfgTicker := time.NewTicker(1500 * time.Millisecond)
		defer hbTicker.Stop()
		defer cfgTicker.Stop()
		for {
			select {
			case <-hbDone:
				return
			case <-ctx.Done():
				t.closeGracefully()
				return
			case <-hbTicker.C:
				t.sendHello(protocol.FrameDeviceHeartbeat)
			case <-cfgTicker.C:
				t.checkConfigModified()
			}
		}
	}()
	defer close(hbDone)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		var frame protocol.DeviceFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			continue
		}
		t.handleInbound(frame)
	}
}

func (t *Tunnel) checkConfigModified() {
	if t.cfgPath == "" {
		return
	}
	info, err := os.Stat(t.cfgPath)
	if err != nil {
		return
	}
	t.cfgMu.RLock()
	prev := t.lastMod
	t.cfgMu.RUnlock()
	if info.ModTime().After(prev) {
		t.ReloadConfig()
	}
}

func (t *Tunnel) sendHello(frameType string) {
	clis := DetectInstalledCLIs(t.adapters)
	t.cfgMu.RLock()
	cfg := t.cfg
	models := t.models
	t.cfgMu.RUnlock()

	dirs := cfg.SharedDirs
	if dirs == nil {
		dirs = []domain.DeviceDirectory{}
	}
	hello := protocol.DeviceHelloPayload{
		Name:            cfg.DeviceName,
		Hostname:        cfg.Hostname,
		OS:              cfg.OS,
		Location:        cfg.Location,
		InstalledClis:   clis,
		InstalledModels: models,
		Directories:     dirs,
	}
	f, err := protocol.NewDeviceFrame(frameType, cfg.DeviceID, "", "", "", hello)
	if err == nil {
		t.sendFrame(f)
	}
}

func (t *Tunnel) handleInbound(frame protocol.DeviceFrame) {
	switch frame.Type {
	case protocol.FrameDispatchJob:
		var job protocol.DispatchJobPayload
		if err := json.Unmarshal(frame.Payload, &job); err == nil {
			log.Printf("[teefd] received job %s (%s) in %s", job.JobID, job.CliRuntime, job.WorkingDir)
			go func() { _ = t.runner.StartJob(job) }()
		}
	case protocol.FrameSteerPod:
		var p protocol.SteerPodPayload
		if err := json.Unmarshal(frame.Payload, &p); err == nil {
			go t.runner.Steer(frame.JobID, p)
		}
	case protocol.FrameGateResolved:
		var p protocol.GateResolvedPayload
		if err := json.Unmarshal(frame.Payload, &p); err == nil {
			t.runner.ResolveGate(frame.JobID, p)
		}
	case protocol.FrameCancelExecution:
		var p protocol.CancelExecutionPayload
		_ = json.Unmarshal(frame.Payload, &p)
		log.Printf("[teefd] cancelling job %s: %s", frame.JobID, p.Reason)
		go t.runner.Cancel(frame.JobID, p.Reason)
	case protocol.FrameBrowserControl:
		var p protocol.BrowserControlPayload
		_ = json.Unmarshal(frame.Payload, &p)
		go func(reqID, wsID, nodeID string) {
			t.cfgMu.RLock()
			devID := t.cfg.DeviceID
			t.cfgMu.RUnlock()
			reply, err := protocol.NewDeviceFrame(protocol.FrameBrowserControlRes, devID, "", wsID, nodeID, t.browserControl(nodeID, p))
			if err == nil {
				reply.RequestID = reqID
				t.sendFrame(reply)
			}
		}(frame.RequestID, frame.WorkspaceID, frame.NodeID)
	case protocol.FrameBrowserInput:
		var ev protocol.BrowserInput
		if t.inputs == nil || json.Unmarshal(frame.Payload, &ev) != nil {
			break
		}
		select {
		case t.inputs <- browserInput{nodeID: frame.NodeID, ev: ev}:
		default:
			log.Printf("[teefd] browser input queue full; dropped %s", ev.Type)
		}
	case protocol.FrameListFilesReq:
		var req protocol.ListFilesReqPayload
		_ = json.Unmarshal(frame.Payload, &req)
		go func(reqID string, r protocol.ListFilesReqPayload) {
			t.cfgMu.RLock()
			devID := t.cfg.DeviceID
			t.cfgMu.RUnlock()
			res := ListFiles(t.sandbox, r)
			reply, err := protocol.NewDeviceFrame(protocol.FrameListFilesRes, devID, "", "", "", res)
			if err == nil {
				reply.RequestID = reqID
				t.sendFrame(reply)
			}
		}(frame.RequestID, req)
	case protocol.FrameReadFileReq:
		var req protocol.ReadFileReqPayload
		_ = json.Unmarshal(frame.Payload, &req)
		go func(reqID string, r protocol.ReadFileReqPayload) {
			t.cfgMu.RLock()
			devID := t.cfg.DeviceID
			t.cfgMu.RUnlock()
			res := ReadFile(t.sandbox, r)
			reply, err := protocol.NewDeviceFrame(protocol.FrameReadFileRes, devID, "", "", "", res)
			if err == nil {
				reply.RequestID = reqID
				t.sendFrame(reply)
			}
		}(frame.RequestID, req)
	case protocol.FrameReadImageReq:
		var req protocol.ReadImageReqPayload
		_ = json.Unmarshal(frame.Payload, &req)
		go func(reqID string, r protocol.ReadImageReqPayload) {
			t.cfgMu.RLock()
			devID := t.cfg.DeviceID
			t.cfgMu.RUnlock()
			res := ReadImage(t.sandbox, r)
			reply, err := protocol.NewDeviceFrame(protocol.FrameReadImageRes, devID, "", "", "", res)
			if err == nil {
				reply.RequestID = reqID
				t.sendFrame(reply)
			}
		}(frame.RequestID, req)
	case protocol.FrameOrchestratorAskReq:
		var req protocol.OrchestratorAskReqPayload
		_ = json.Unmarshal(frame.Payload, &req)
		go func(reqID string, r protocol.OrchestratorAskReqPayload) {
			t.cfgMu.RLock()
			devID := t.cfg.DeviceID
			t.cfgMu.RUnlock()
			log.Printf("[teefd] running orchestrator AI prompt (cli=%q, model=%q)", r.CliRuntime, r.Model)
			res := RunOrchestratorPrompt(context.Background(), t.adapters, r)
			reply, err := protocol.NewDeviceFrame(protocol.FrameOrchestratorAskRes, devID, "", "", "", res)
			if err == nil {
				reply.RequestID = reqID
				t.sendFrame(reply)
			}
		}(frame.RequestID, req)
	}
}
