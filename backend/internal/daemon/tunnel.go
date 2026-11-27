package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/gorilla/websocket"
)

type Tunnel struct {
	cfg      *Config
	adapters []CLIAdapter
	runner   *Runner

	writeMu sync.Mutex
	conn    *websocket.Conn
}

func NewTunnel(cfg *Config, adapters []CLIAdapter) (*Tunnel, error) {
	roots := make([]string, 0, len(cfg.SharedDirs))
	for _, d := range cfg.SharedDirs {
		roots = append(roots, d.Path)
	}
	sb, err := NewSandbox(roots)
	if err != nil {
		return nil, err
	}
	t := &Tunnel{cfg: cfg, adapters: adapters}
	t.runner = NewRunner(cfg.DeviceID, sb, adapters, t.sendFrame)
	return t, nil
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
	wsEndpoint, err := hubWSURL(t.cfg.HubURL)
	if err != nil {
		return fmt.Errorf("invalid hub url: %w", err)
	}
	backoff := time.Second

	for {
		if ctx.Err() != nil {
			t.runner.CancelAll("daemon shutdown")
			return nil
		}
		err := t.connectAndServe(ctx, wsEndpoint)
		if ctx.Err() != nil {
			t.runner.CancelAll("daemon shutdown")
			return nil
		}
		log.Printf("[teefd] tunnel disconnected (%v); reconnecting in %v...", err, backoff)
		select {
		case <-ctx.Done():
			t.runner.CancelAll("daemon shutdown")
			return nil
		case <-time.After(backoff):
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (t *Tunnel) connectAndServe(ctx context.Context, wsEndpoint string) error {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+t.cfg.DeviceToken)
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsEndpoint, headers)
	if err != nil {
		return err
	}

	t.writeMu.Lock()
	t.conn = conn
	t.writeMu.Unlock()
	defer func() {
		t.writeMu.Lock()
		t.conn = nil
		t.writeMu.Unlock()
		_ = conn.Close()
	}()

	log.Printf("[teefd] connected to Hub at %s as %s (%s)", wsEndpoint, t.cfg.DeviceName, t.cfg.DeviceID)
	t.sendHello(protocol.FrameDeviceHello)

	hbDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-hbDone:
				return
			case <-ctx.Done():
				_ = conn.Close()
				return
			case <-ticker.C:
				t.sendHello(protocol.FrameDeviceHeartbeat)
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

func (t *Tunnel) sendHello(frameType string) {
	clis := DetectInstalledCLIs(t.adapters)
	hello := protocol.DeviceHelloPayload{
		Name:          t.cfg.DeviceName,
		Hostname:      t.cfg.Hostname,
		OS:            t.cfg.OS,
		Location:      t.cfg.Location,
		InstalledClis: clis,
		Directories:   t.cfg.SharedDirs,
	}
	f, err := protocol.NewDeviceFrame(frameType, t.cfg.DeviceID, "", "", "", hello)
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
			t.runner.Steer(frame.JobID, p.Directive)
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
	}
}
