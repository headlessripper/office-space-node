package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// BranchProxy implements Relay for branch mode.
//
// Each device that connects to the branch node gets a dedicated upstream WebSocket
// connection to the primary node. The branch is completely transparent — the primary
// sees the real device_id, platform, and name and handles all routing logic.
// This means no branch-specific changes are needed on the primary or in the app.
type BranchProxy struct {
	cfg       *Config
	lic       *LicenseInfo
	nodeId    string
	pairs     map[string]*proxyPair // deviceId → proxyPair
	mu        sync.Mutex
	count     atomic.Int32
	snap      atomic.Value // stores *hubSnapshot
	startTime time.Time
}

// proxyPair holds the two WebSocket connections for a single device.
type proxyPair struct {
	device   *websocket.Conn // branch ↔ device
	upstream *websocket.Conn // branch ↔ primary
}

func newBranchProxy(nodeId string, lic *LicenseInfo, cfg *Config) *BranchProxy {
	b := &BranchProxy{
		cfg:       cfg,
		lic:       lic,
		nodeId:    nodeId,
		pairs:     make(map[string]*proxyPair),
		startTime: time.Now(),
	}
	b.snap.Store(&hubSnapshot{})
	return b
}

func (b *BranchProxy) ConnectedCount() int {
	return int(b.count.Load())
}

func (b *BranchProxy) Connections() []ConnectionInfo {
	return b.snap.Load().(*hubSnapshot).connections
}

func (b *BranchProxy) Kick(deviceId string) bool {
	b.mu.Lock()
	pair, ok := b.pairs[deviceId]
	b.mu.Unlock()
	if !ok {
		return false
	}
	_ = pair.device.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(4010, "device revoked by administrator"),
		time.Now().Add(writeWait),
	)
	pair.device.Close()
	return true
}

// ServeWS handles an incoming device connection, dials the primary, and proxies bidirectionally.
func (b *BranchProxy) ServeWS(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	deviceId := q.Get("device_id")
	platform  := q.Get("platform")
	name      := q.Get("name")

	if deviceId == "" {
		http.Error(w, "device_id required", http.StatusBadRequest)
		return
	}

	// Upgrade the device connection first.
	deviceConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[branch] upgrade error for device=%s: %v", deviceId, err)
		return
	}

	// Dial the primary node, forwarding the device's identity in the URL.
	primaryURL, err := buildPrimaryURL(b.cfg.PrimaryURL, b.cfg.OrgKey, deviceId, platform, name)
	if err != nil {
		log.Printf("[branch] bad primary URL: %v", err)
		deviceConn.Close()
		return
	}

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	upstreamConn, _, err := dialer.Dial(primaryURL, nil)
	if err != nil {
		log.Printf("[branch] failed to dial primary for device=%s: %v", deviceId, err)
		deviceConn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "relay unavailable"),
			time.Now().Add(writeWait),
		)
		deviceConn.Close()
		return
	}

	pair := &proxyPair{device: deviceConn, upstream: upstreamConn}

	b.mu.Lock()
	b.pairs[deviceId] = pair
	b.mu.Unlock()
	b.count.Add(1)
	b.updateSnapshot()

	log.Printf("[branch] device=%s connected via primary=%s", deviceId, b.cfg.PrimaryURL)

	done := make(chan struct{}, 2)

	// device → primary
	go func() {
		proxyFrames(deviceId, "device→primary", deviceConn, upstreamConn)
		done <- struct{}{}
	}()

	// primary → device
	go func() {
		proxyFrames(deviceId, "primary→device", upstreamConn, deviceConn)
		done <- struct{}{}
	}()

	// Wait for either direction to close, then tear down both.
	<-done
	deviceConn.Close()
	upstreamConn.Close()
	<-done // drain second goroutine

	b.mu.Lock()
	delete(b.pairs, deviceId)
	b.mu.Unlock()
	b.count.Add(-1)
	b.updateSnapshot()

	log.Printf("[branch] device=%s disconnected", deviceId)
}

// proxyFrames copies WebSocket frames from src to dst until an error occurs.
func proxyFrames(deviceId, direction string, src, dst *websocket.Conn) {
	src.SetReadLimit(maxMessageSize)
	for {
		msgType, payload, err := src.ReadMessage()
		if err != nil {
			return
		}
		dst.SetWriteDeadline(time.Now().Add(writeWait))
		if err := dst.WriteMessage(msgType, payload); err != nil {
			return
		}
		_ = direction // used for debugging context — remove if unwanted
	}
}

// buildPrimaryURL constructs the WebSocket URL for connecting to the primary node.
func buildPrimaryURL(primaryURL, orgKey, deviceId, platform, name string) (string, error) {
	u, err := url.Parse(primaryURL)
	if err != nil {
		return "", fmt.Errorf("parsing primary URL %q: %w", primaryURL, err)
	}
	q := u.Query()
	q.Set("key", orgKey)
	q.Set("device_id", deviceId)
	if platform != "" {
		q.Set("platform", platform)
	}
	if name != "" {
		q.Set("name", name)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (b *BranchProxy) updateSnapshot() {
	b.mu.Lock()
	conns := make([]ConnectionInfo, 0, len(b.pairs))
	for id := range b.pairs {
		conns = append(conns, ConnectionInfo{DeviceId: id})
	}
	b.mu.Unlock()
	b.snap.Store(&hubSnapshot{connections: conns, count: len(conns)})
}
