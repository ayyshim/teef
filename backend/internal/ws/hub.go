package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var ErrDeviceOffline = errors.New("device is not connected")

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

type safeConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *safeConn) WriteJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(v)
}

func (c *safeConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.Close()
}

type DeviceHandlers struct {
	OnFrame      func(deviceID string, frame protocol.DeviceFrame)
	OnDisconnect func(deviceID string)
}

type Hub struct {
	mu          sync.RWMutex
	browsers    map[string]map[*safeConn]struct{} // workspaceID -> conns
	devices     map[string]*safeConn              // deviceID -> conn
	devHandlers DeviceHandlers

	pendingMu sync.Mutex
	pending   map[string]chan protocol.DeviceFrame // requestId -> response chan
}

func NewHub() *Hub {
	return &Hub{
		browsers: make(map[string]map[*safeConn]struct{}),
		devices:  make(map[string]*safeConn),
		pending:  make(map[string]chan protocol.DeviceFrame),
	}
}

func (h *Hub) SetDeviceHandlers(handlers DeviceHandlers) {
	h.mu.Lock()
	h.devHandlers = handlers
	h.mu.Unlock()
}

func (h *Hub) ServeBrowserWS(w http.ResponseWriter, r *http.Request, workspaceID string, initialPayload any) {
	if workspaceID == "" {
		http.Error(w, "workspaceId required", http.StatusBadRequest)
		return
	}
	rawConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] browser upgrade failed: %v", err)
		return
	}
	sc := &safeConn{conn: rawConn}

	h.mu.Lock()
	if h.browsers[workspaceID] == nil {
		h.browsers[workspaceID] = make(map[*safeConn]struct{})
	}
	h.browsers[workspaceID][sc] = struct{}{}
	h.mu.Unlock()

	if initialPayload != nil {
		_ = sc.WriteJSON(protocol.BrowserEvent{
			Type:        protocol.EventSnapshot,
			WorkspaceID: workspaceID,
			Timestamp:   time.Now().UTC(),
			Payload:     initialPayload,
		})
	}

	defer func() {
		h.mu.Lock()
		if set := h.browsers[workspaceID]; set != nil {
			delete(set, sc)
			if len(set) == 0 {
				delete(h.browsers, workspaceID)
			}
		}
		h.mu.Unlock()
		_ = sc.Close()
	}()

	rawConn.SetReadLimit(1 << 20)
	_ = rawConn.SetReadDeadline(time.Now().Add(90 * time.Second))
	rawConn.SetPongHandler(func(string) error {
		_ = rawConn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				sc.mu.Lock()
				_ = sc.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				err := sc.conn.WriteMessage(websocket.PingMessage, nil)
				sc.mu.Unlock()
				if err != nil {
					_ = sc.Close()
					return
				}
			}
		}
	}()
	defer close(done)

	for {
		if _, _, err := rawConn.ReadMessage(); err != nil {
			return
		}
		_ = rawConn.SetReadDeadline(time.Now().Add(90 * time.Second))
	}
}

func (h *Hub) ServeDeviceWS(w http.ResponseWriter, r *http.Request, deviceID string) {
	rawConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] device upgrade failed for %s: %v", deviceID, err)
		return
	}
	sc := &safeConn{conn: rawConn}

	h.mu.Lock()
	if prev := h.devices[deviceID]; prev != nil {
		_ = prev.Close()
	}
	h.devices[deviceID] = sc
	handlers := h.devHandlers
	h.mu.Unlock()

	log.Printf("[ws] device connected: %s", deviceID)

	defer func() {
		h.mu.Lock()
		disconnected := false
		if h.devices[deviceID] == sc {
			delete(h.devices, deviceID)
			disconnected = true
		}
		h.mu.Unlock()
		_ = sc.Close()
		if disconnected {
			log.Printf("[ws] device disconnected: %s", deviceID)
			if handlers.OnDisconnect != nil {
				handlers.OnDisconnect(deviceID)
			}
		}
	}()

	rawConn.SetReadLimit(8 << 20)
	_ = rawConn.SetReadDeadline(time.Now().Add(45 * time.Second))
	rawConn.SetPongHandler(func(string) error {
		_ = rawConn.SetReadDeadline(time.Now().Add(45 * time.Second))
		return nil
	})

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				sc.mu.Lock()
				_ = sc.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				err := sc.conn.WriteMessage(websocket.PingMessage, nil)
				sc.mu.Unlock()
				if err != nil {
					_ = sc.Close()
					return
				}
			}
		}
	}()
	defer close(done)

	for {
		_, data, err := rawConn.ReadMessage()
		if err != nil {
			return
		}
		_ = rawConn.SetReadDeadline(time.Now().Add(45 * time.Second))
		var frame protocol.DeviceFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			log.Printf("[ws] invalid device frame from %s: %v", deviceID, err)
			continue
		}
		frame.DeviceID = deviceID
		if frame.Type == protocol.FramePing {
			pong, _ := protocol.NewDeviceFrame(protocol.FramePong, deviceID, "", "", "", nil)
			_ = sc.WriteJSON(pong)
			continue
		}
		if frame.RequestID != "" {
			h.pendingMu.Lock()
			ch, ok := h.pending[frame.RequestID]
			if ok {
				delete(h.pending, frame.RequestID)
			}
			h.pendingMu.Unlock()
			if ok {
				select {
				case ch <- frame:
				default:
				}
				continue
			}
		}
		if handlers.OnFrame != nil {
			handlers.OnFrame(deviceID, frame)
		}
	}
}

func (h *Hub) Broadcast(workspaceID, eventType string, payload any) {
	if workspaceID == "" {
		return
	}
	ev := protocol.BrowserEvent{
		Type:        eventType,
		WorkspaceID: workspaceID,
		Timestamp:   time.Now().UTC(),
		Payload:     payload,
	}
	h.mu.RLock()
	conns := make([]*safeConn, 0, len(h.browsers[workspaceID]))
	for c := range h.browsers[workspaceID] {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	for _, c := range conns {
		if err := c.WriteJSON(ev); err != nil {
			_ = c.Close()
		}
	}
}

// BroadcastScoped sends a workspace-specific payload to each subscribed workspace room,
// ensuring no workspace ever receives another workspace's private state.
func (h *Hub) BroadcastScoped(eventType string, payloadForWorkspace func(workspaceID string) (any, bool)) {
	if payloadForWorkspace == nil {
		return
	}
	h.mu.RLock()
	targets := make(map[string][]*safeConn, len(h.browsers))
	for wsID, set := range h.browsers {
		if wsID == "" || len(set) == 0 {
			continue
		}
		list := make([]*safeConn, 0, len(set))
		for c := range set {
			list = append(list, c)
		}
		targets[wsID] = list
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	for wsID, conns := range targets {
		payload, ok := payloadForWorkspace(wsID)
		if !ok {
			continue
		}
		ev := protocol.BrowserEvent{
			Type:        eventType,
			WorkspaceID: wsID,
			Timestamp:   now,
			Payload:     payload,
		}
		for _, c := range conns {
			if err := c.WriteJSON(ev); err != nil {
				_ = c.Close()
			}
		}
	}
}

func (h *Hub) BroadcastAll(eventType string, payload any) {
	h.mu.RLock()
	targets := make(map[string][]*safeConn, len(h.browsers))
	for wsID, set := range h.browsers {
		list := make([]*safeConn, 0, len(set))
		for c := range set {
			list = append(list, c)
		}
		targets[wsID] = list
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	for wsID, conns := range targets {
		ev := protocol.BrowserEvent{
			Type:        eventType,
			WorkspaceID: wsID,
			Timestamp:   now,
			Payload:     payload,
		}
		for _, c := range conns {
			if err := c.WriteJSON(ev); err != nil {
				_ = c.Close()
			}
		}
	}
}

func (h *Hub) IsDeviceConnected(deviceID string) bool {
	h.mu.RLock()
	_, ok := h.devices[deviceID]
	h.mu.RUnlock()
	return ok
}

func (h *Hub) SendToDevice(deviceID string, frame protocol.DeviceFrame) bool {
	h.mu.RLock()
	sc := h.devices[deviceID]
	h.mu.RUnlock()
	if sc == nil {
		return false
	}
	if err := sc.WriteJSON(frame); err != nil {
		_ = sc.Close()
		return false
	}
	return true
}

// RequestDevice sends a frame with a RequestID to a connected device and awaits the correlated reply frame.
func (h *Hub) RequestDevice(ctx context.Context, deviceID string, frame protocol.DeviceFrame) (protocol.DeviceFrame, error) {
	h.mu.RLock()
	sc := h.devices[deviceID]
	h.mu.RUnlock()
	if sc == nil {
		return protocol.DeviceFrame{}, ErrDeviceOffline
	}
	if frame.RequestID == "" {
		frame.RequestID = "req-" + uuid.NewString()[:8]
	}
	ch := make(chan protocol.DeviceFrame, 1)
	h.pendingMu.Lock()
	h.pending[frame.RequestID] = ch
	h.pendingMu.Unlock()
	defer func() {
		h.pendingMu.Lock()
		delete(h.pending, frame.RequestID)
		h.pendingMu.Unlock()
	}()

	if err := sc.WriteJSON(frame); err != nil {
		_ = sc.Close()
		return protocol.DeviceFrame{}, err
	}
	select {
	case resp := <-ch:
		return resp, nil
	case <-ctx.Done():
		return protocol.DeviceFrame{}, ctx.Err()
	}
}

func (h *Hub) DisconnectDevice(deviceID string) {
	h.mu.Lock()
	sc := h.devices[deviceID]
	delete(h.devices, deviceID)
	h.mu.Unlock()
	if sc != nil {
		_ = sc.Close()
	}
}
