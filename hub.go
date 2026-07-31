package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingInterval   = 25 * time.Second
	maxMessageSize = 256 * 1024 * 1024 // 256 MB
	sendBufferSize = 512
	transferIDLen  = 36 // UUID string length e.g. "550e8400-e29b-41d4-a716-446655440000"

	// protocolVersion is the ETPv2 capability this relay advertises to every
	// connecting peer (see the Dart client's SwiftDevice.protocolVersion /
	// kEtpv2ProtocolVersion). This relay speaks ETPv2 exclusively — the
	// legacy per-file relay protocol has been removed entirely — so this is
	// unconditional, not read from config.
	protocolVersion = 2
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  64 * 1024,
	WriteBufferSize: 64 * 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// ConnectionInfo is the snapshot view of a single connected device.
type ConnectionInfo struct {
	DeviceId    string    `json:"device_id"`
	Platform    string    `json:"platform"`
	Name        string    `json:"name"`
	ConnectedAt time.Time `json:"connected_at"`
}

// hubSnapshot is an atomically-swapped read view of hub state.
// Stored as *hubSnapshot in an atomic.Value so reads are lock-free.
type hubSnapshot struct {
	connections []ConnectionInfo
	count       int
}

// Relay is the interface management.go and main.go use to interact with the relay,
// regardless of whether it is a Hub (primary) or BranchProxy (branch).
type Relay interface {
	ServeWS(w http.ResponseWriter, r *http.Request)
	ConnectedCount() int
	Connections() []ConnectionInfo
	Kick(deviceId string) bool
}

// client represents a single connected SwiftDrop device.
type client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan []byte // outbound frames
	deviceId string
	platform string
	name     string
	joined   time.Time
}

// jsonMsg is used for JSON routing between devices.
type jsonMsg struct {
	sender  *client
	payload []byte
}

// binaryMsg is used for binary frame routing. Carries just the sender's
// device id (not a *client) so it can originate from either a control
// connection's readPump or a data connection's dataReadPump uniformly.
type binaryMsg struct {
	senderDeviceId string
	payload        []byte
}

// Hub is the primary-mode relay. All map mutations run in a single goroutine (run).
// External reads use an atomic snapshot.
type Hub struct {
	cfg            *Config
	lic            *LicenseInfo
	nodeId         string
	clients        map[string]*client       // deviceId → *client
	transfers      map[string]string        // sessionId → targetDeviceId
	dataConns      map[string][]*dataClient // deviceId → open role=data connections
	dataRRIndex    map[string]int           // deviceId → round-robin cursor
	register       chan *client
	unregister     chan *client
	registerData   chan dataRegisterMsg
	unregisterData chan *dataClient
	routeJSON      chan jsonMsg
	routeBin       chan binaryMsg
	kick           chan string  // deviceId to forcibly close
	snap           atomic.Value // stores *hubSnapshot
	startTime      time.Time
}

func newHub(nodeId string, lic *LicenseInfo, cfg *Config) *Hub {
	h := &Hub{
		cfg:            cfg,
		lic:            lic,
		nodeId:         nodeId,
		clients:        make(map[string]*client),
		transfers:      make(map[string]string),
		dataConns:      make(map[string][]*dataClient),
		dataRRIndex:    make(map[string]int),
		register:       make(chan *client, 64),
		unregister:     make(chan *client, 64),
		registerData:   make(chan dataRegisterMsg, 64),
		unregisterData: make(chan *dataClient, 64),
		routeJSON:      make(chan jsonMsg, 512),
		routeBin:       make(chan binaryMsg, 512),
		kick:           make(chan string, 64),
		startTime:      time.Now(),
	}
	h.snap.Store(&hubSnapshot{})
	return h
}

func (h *Hub) ConnectedCount() int {
	return h.snap.Load().(*hubSnapshot).count
}

func (h *Hub) Connections() []ConnectionInfo {
	snap := h.snap.Load().(*hubSnapshot)
	out := make([]ConnectionInfo, len(snap.connections))
	copy(out, snap.connections)
	return out
}

func (h *Hub) Kick(deviceId string) bool {
	select {
	case h.kick <- deviceId:
		return true
	default:
		return false
	}
}

// run is the hub's single-goroutine event loop. All map mutations happen here.
func (h *Hub) run() {
	for {
		select {
		case c := <-h.register:
			// If a client with this deviceId is already registered (a stale
			// connection that hasn't timed out yet, e.g. the device dropped Wi-Fi
			// and reconnected), evict the old one FIRST. Without this, the old
			// connection's eventual unregister would delete the NEW client from
			// the map and tear down the live connection.
			if old, ok := h.clients[c.deviceId]; ok && old != c {
				old.conn.Close()
				close(old.send)
				// No peer_left broadcast, the device is reconnecting, not leaving.
			}
			h.clients[c.deviceId] = c
			h.publishSnapshot()
			h.sendWelcome(c)
			h.broadcastPeerJoined(c)
			emitNodeEvent("device.connected", map[string]interface{}{
				"deviceId": c.deviceId,
				"platform": c.platform,
				"name":     c.name,
			})

		case c := <-h.unregister:
			// Only unregister if the map still points to THIS exact client.
			// A reconnected client may have already replaced it (see register),
			// in which case this stale unregister must be ignored.
			if existing, ok := h.clients[c.deviceId]; ok && existing == c {
				delete(h.clients, c.deviceId)
				close(c.send)
				h.publishSnapshot()
				h.broadcastPeerLeft(c.deviceId)
				emitNodeEvent("device.disconnected", map[string]interface{}{
					"deviceId": c.deviceId,
				})
			}

		case reg := <-h.registerData:
			existing := h.dataConns[reg.client.deviceId]
			if len(existing) >= maxDataConnsPerDevice {
				reg.result <- false
				continue
			}
			h.dataConns[reg.client.deviceId] = append(existing, reg.client)
			reg.result <- true

		case dc := <-h.unregisterData:
			conns := h.dataConns[dc.deviceId]
			for i, c := range conns {
				if c == dc {
					conns = append(conns[:i], conns[i+1:]...)
					break
				}
			}
			if len(conns) == 0 {
				delete(h.dataConns, dc.deviceId)
				delete(h.dataRRIndex, dc.deviceId)
			} else {
				h.dataConns[dc.deviceId] = conns
			}

		case msg := <-h.routeJSON:
			h.handleJSON(msg.sender, msg.payload)

		case msg := <-h.routeBin:
			h.handleBinary(msg.senderDeviceId, msg.payload)

		case deviceId := <-h.kick:
			if c, ok := h.clients[deviceId]; ok {
				// Close code 4010 = device revoked
				_ = c.conn.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(4010, "device revoked by administrator"),
					time.Now().Add(writeWait),
				)
				c.conn.Close()
			}
		}
	}
}

// publishSnapshot replaces the atomic snapshot with a fresh copy of current state.
// Called only from the hub run() goroutine.
func (h *Hub) publishSnapshot() {
	conns := make([]ConnectionInfo, 0, len(h.clients))
	for _, c := range h.clients {
		conns = append(conns, ConnectionInfo{
			DeviceId:    c.deviceId,
			Platform:    c.platform,
			Name:        c.name,
			ConnectedAt: c.joined,
		})
	}
	h.snap.Store(&hubSnapshot{connections: conns, count: len(conns)})
}

// sendWelcome sends the welcome message to a newly registered client.
func (h *Hub) sendWelcome(c *client) {
	peers := make([]map[string]interface{}, 0, len(h.clients)-1)
	for _, p := range h.clients {
		if p.deviceId == c.deviceId {
			continue
		}
		peers = append(peers, map[string]interface{}{
			"device_id":        p.deviceId,
			"platform":         p.platform,
			"name":             p.name,
			"online":           true,
			"protocol_version": protocolVersion,
		})
	}
	msg := map[string]interface{}{
		"type":       "welcome",
		"device_id":  c.deviceId,
		"peers":      peers,
		"plan":       h.lic.Plan,
		"relay_mode": "node",
	}
	h.sendJSON(c, msg)
}

// broadcastPeerJoined sends peer_joined to all clients except the new one.
func (h *Hub) broadcastPeerJoined(c *client) {
	msg := map[string]interface{}{
		"type":             "peer_joined",
		"device_id":        c.deviceId,
		"platform":         c.platform,
		"name":             c.name,
		"protocol_version": protocolVersion,
	}
	b, _ := json.Marshal(msg)
	for _, p := range h.clients {
		if p.deviceId == c.deviceId {
			continue
		}
		h.trySend(p, b)
	}
}

// broadcastPeerLeft sends peer_left to all remaining clients.
func (h *Hub) broadcastPeerLeft(deviceId string) {
	msg := map[string]interface{}{
		"type":      "peer_left",
		"device_id": deviceId,
	}
	b, _ := json.Marshal(msg)
	for _, p := range h.clients {
		h.trySend(p, b)
	}
}

// handleJSON routes a JSON message from a sender to the correct recipient(s).
//
// Mirrors the ETPv2 relay protocol exactly (the Python swiftdrop-relay is the
// reference implementation). The recipient field is "to_device_id" (NOT
// "target_device_id"). Forwarded messages are tagged with the sender's
// from_id / from_name. The binary routing table (session_id to receiver) is
// populated on transfer_session_response (the responder IS the receiver of
// the binary blocks), and removed on transfer_session_complete.
func (h *Hub) handleJSON(sender *client, payload []byte) {
	var env map[string]interface{}
	if err := json.Unmarshal(payload, &env); err != nil {
		return
	}

	msgType, _ := env["type"].(string)
	toId, _ := env["to_device_id"].(string)
	// ETPv2 keys every session-scoped message by session_id (a UUID, same
	// 36-byte length the binary frame prefix uses for routing).
	sid, _ := env["session_id"].(string)

	switch msgType {
	case "pong":
		// Keepalive reply, no routing needed.

	case "transfer_session_request":
		// Capture transfer metadata for analytics (best-effort — pulled from
		// the manifest's first file entry), then forward the request to the
		// receiver, tagging the sender. The manifest itself is forwarded
		// opaquely as part of `env` — this relay never needs to parse it.
		name, size := sessionMeta(env)
		analyticsRequest(sid, sender.deviceId, toId, name, size)
		if toId != "" {
			h.forwardTo(sender, toId, env)
		}

	case "transfer_session_response":
		// The responder is the device that will RECEIVE the binary blocks.
		// Record session_id -> receiver so binary frames route correctly.
		// `receiver_missing_blocks` (resume only) rides along in `env`
		// unchanged — forwardTo marshals the whole envelope, not a reduced
		// copy, so no special-casing is needed here.
		status, _ := env["status"].(string)
		if sid != "" && status == "ok" {
			h.transfers[sid] = sender.deviceId
		}
		if toId != "" {
			h.forwardTo(sender, toId, env)
		}

	case "transfer_session_complete":
		if sid != "" {
			delete(h.transfers, sid)
			analyticsComplete(sid)
		}
		if toId != "" {
			h.forwardTo(sender, toId, env)
		}

	default:
		// All other message types (message, text, file, clipboard, receipt,
		// typing, call_*, group_*): targeted if to_device_id is set, else
		// broadcast to every other device in the org.
		analyticsMessage(msgType, sender.deviceId)
		if toId != "" {
			h.forwardTo(sender, toId, env)
		} else {
			h.broadcastFrom(sender, env)
		}
	}
}

// sessionMeta pulls a display name and declared size out of a
// transfer_session_request envelope's manifest, for analytics only — this
// relay never needs the manifest for routing (frames route purely off the
// session_id prefix). Best-effort: returns zero values if the manifest is
// missing or shaped unexpectedly rather than failing the request.
func sessionMeta(env map[string]interface{}) (string, int64) {
	manifest, ok := env["manifest"].(map[string]interface{})
	if !ok {
		return "", 0
	}
	files, ok := manifest["files"].([]interface{})
	if !ok || len(files) == 0 {
		return "", 0
	}
	first, ok := files[0].(map[string]interface{})
	if !ok {
		return "", 0
	}
	name, _ := first["relative_path"].(string)
	var size int64
	if v, ok := first["size"].(float64); ok {
		size = int64(v)
	}
	if len(files) > 1 {
		name = name + fmt.Sprintf(" (+%d more)", len(files)-1)
	}
	return name, size
}

// forwardTo tags the envelope with the sender's identity and delivers it to a
// single device (no-op if that device isn't connected to this node).
func (h *Hub) forwardTo(sender *client, toId string, env map[string]interface{}) {
	dest, ok := h.clients[toId]
	if !ok {
		return
	}
	env["from_id"] = sender.deviceId
	if sender.name != "" {
		env["from_name"] = sender.name
	}
	if b, err := json.Marshal(env); err == nil {
		h.trySend(dest, b)
	}
}

// broadcastFrom tags the envelope with the sender's identity and delivers it to
// every connected device except the sender.
func (h *Hub) broadcastFrom(sender *client, env map[string]interface{}) {
	env["from_id"] = sender.deviceId
	if sender.name != "" {
		env["from_name"] = sender.name
	}
	b, err := json.Marshal(env)
	if err != nil {
		return
	}
	for _, p := range h.clients {
		if p.deviceId != sender.deviceId {
			h.trySend(p, b)
		}
	}
}

// handleBinary routes a binary frame using the session_id prefix — this is
// the ONLY thing about a frame this relay ever inspects; the ETPv2 header
// and payload behind the prefix are opaque to it (see FrameCodec.encodeRelay
// on the Dart side: [36B session_id][9B header][data]).
//
// Delivery prefers the target device's `role=data` connections (round-robin
// across however many it has open) so a receiver's inbound throughput isn't
// bottlenecked on its single control socket; falls back to the control
// connection only if the device has no data connections open.
func (h *Hub) handleBinary(senderDeviceId string, payload []byte) {
	if len(payload) <= transferIDLen {
		return
	}
	sessionId := string(payload[:transferIDLen])
	targetId, ok := h.transfers[sessionId]
	if !ok {
		return // transfer_session_response not yet received, or already complete
	}
	analyticsBytes(sessionId, senderDeviceId, len(payload)-transferIDLen)

	if dc := h.pickDataConn(targetId); dc != nil {
		trySendData(dc, payload)
		return
	}
	if dest, ok := h.clients[targetId]; ok {
		h.trySend(dest, payload)
	}
}

// pickDataConn round-robins across deviceId's open role=data connections.
// Only called from the run() goroutine, so no locking is needed — the
// dataConns/dataRRIndex maps are exactly as up to date as run()'s own
// register/unregister processing, which happens synchronously in the same
// goroutine (a dead connection is removed the instant its unregisterData
// arrives, so there are no stale entries to prune here).
func (h *Hub) pickDataConn(deviceId string) *dataClient {
	conns := h.dataConns[deviceId]
	if len(conns) == 0 {
		return nil
	}
	idx := h.dataRRIndex[deviceId] % len(conns)
	h.dataRRIndex[deviceId] = idx + 1
	return conns[idx]
}

func (h *Hub) sendJSON(c *client, v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.trySend(c, b)
}

func (h *Hub) trySend(c *client, b []byte) {
	select {
	case c.send <- b:
	default:
		// Client send buffer full, close the connection.
		log.Printf("[hub] send buffer full for device=%s, closing", c.deviceId)
		c.conn.Close()
	}
}

// ServeWS upgrades an HTTP connection to WebSocket and registers the client.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	apiKey := q.Get("key")
	deviceId := q.Get("device_id")
	platform := q.Get("platform")
	name := q.Get("name")
	role := q.Get("role")

	// Validate org API key — shared by both connection roles.
	if h.lic.Mode == LicenseModeOnline && apiKey != h.cfg.OrgKey {
		http.Error(w, "invalid key", http.StatusUnauthorized)
		return
	}
	// In airgapped mode, trust any connection (network is private; the node
	// itself is the perimeter).

	if deviceId == "" {
		http.Error(w, "device_id required", http.StatusBadRequest)
		return
	}

	// `role=data` connections are ephemeral, session-scoped, many-per-device
	// parallel block-streaming connections (ETPv2) — branch out BEFORE the
	// control-connection registration path below, since a data connection
	// must NEVER be a takeover candidate for the device's control connection.
	if role == "data" {
		h.serveDataWS(w, r, deviceId)
		return
	}

	if platform == "" {
		platform = "android"
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[hub] upgrade error: %v", err)
		return
	}
	conn.SetReadLimit(maxMessageSize)

	c := &client{
		hub:      h,
		conn:     conn,
		send:     make(chan []byte, sendBufferSize),
		deviceId: deviceId,
		platform: platform,
		name:     name,
		joined:   time.Now(),
	}

	h.register <- c

	go c.writePump()
	c.readPump() // blocks; cleans up on return
}

// readPump reads messages from the WebSocket and dispatches them to the hub.
func (c *client) readPump() {
	defer func() {
		c.hub.unregister <- c
	}()

	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		msgType, payload, err := c.conn.ReadMessage()
		if err != nil {
			// Mobile devices disconnect abruptly all the time (screen sleep,
			// app backgrounded, Wi-Fi<->cellular switch). Codes 1006/1005 and
			// the clean-close codes are all NORMAL, only log genuinely
			// unexpected errors so the log isn't drowned in benign disconnects.
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseNormalClosure,    // 1000
				websocket.CloseGoingAway,        // 1001
				websocket.CloseAbnormalClosure,  // 1006, typical mobile drop
				websocket.CloseNoStatusReceived, // 1005
			) {
				log.Printf("[hub] device=%s read error: %v", c.deviceId, err)
			}
			return
		}

		switch msgType {
		case websocket.TextMessage:
			// JSON message, peek at type, handle pong inline.
			var env struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(payload, &env) == nil && env.Type == "pong" {
				// Reset read deadline on pong (app-level keepalive).
				c.conn.SetReadDeadline(time.Now().Add(pongWait))
				continue
			}
			msg := make([]byte, len(payload))
			copy(msg, payload)
			select {
			case c.hub.routeJSON <- jsonMsg{sender: c, payload: msg}:
			default:
			}

		case websocket.BinaryMessage:
			if len(payload) <= transferIDLen {
				continue
			}
			msg := make([]byte, len(payload))
			copy(msg, payload)
			select {
			case c.hub.routeBin <- binaryMsg{senderDeviceId: c.deviceId, payload: msg}:
			default:
			}
		}
	}
}

// writePump drains the send channel and writes to WebSocket.
// Also sends JSON pings every 25 s matching the PythonAnywhere relay protocol.
func (c *client) writePump() {
	pingTicker := time.NewTicker(pingInterval)
	defer func() {
		pingTicker.Stop()
		c.conn.Close()
	}()

	pingMsg, _ := json.Marshal(map[string]string{"type": "ping"})

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Hub closed the channel, send close frame.
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			// Detect binary vs text by checking for a leading ASCII '{'.
			if len(msg) > 0 && msg[0] == '{' {
				if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			} else {
				if err := c.conn.WriteMessage(websocket.BinaryMessage, msg); err != nil {
					return
				}
			}

		case <-pingTicker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, pingMsg); err != nil {
				return
			}
		}
	}
}

// makeKickHandler returns an HTTP handler for POST /admin/kick/{deviceId}.
// Requires X-Admin-Key header matching adminKey (skipped if adminKey is empty).
func makeKickHandler(relay Relay, adminKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if adminKey != "" && r.Header.Get("X-Admin-Key") != adminKey {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// URL: /admin/kick/<deviceId>
		deviceId := strings.TrimPrefix(r.URL.Path, "/admin/kick/")
		if deviceId == "" {
			http.Error(w, "missing device_id", http.StatusBadRequest)
			return
		}
		found := relay.Kick(deviceId)
		if !found {
			http.Error(w, "device not connected", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}
}
