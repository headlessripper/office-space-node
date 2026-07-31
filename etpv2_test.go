package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// newTestHub builds a Hub in airgapped mode (skips the API-key check) and
// starts its run() goroutine, wired to an httptest server so tests can dial
// in with a real gorilla/websocket client — the only practical way to
// exercise this code, since websocket.Conn isn't an interface that can be
// faked.
func newTestHub(t *testing.T) (*Hub, *httptest.Server) {
	t.Helper()
	lic := &LicenseInfo{Mode: LicenseModeAirgapped, Plan: "business"}
	cfg := &Config{}
	h := newHub("test-node", lic, cfg)
	go h.run()

	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	t.Cleanup(srv.Close)
	return h, srv
}

func dialControl(t *testing.T, srv *httptest.Server, deviceId string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/?device_id=" + deviceId + "&platform=android&name=" + deviceId
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial control for %s: %v", deviceId, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func dialData(t *testing.T, srv *httptest.Server, deviceId, sessionId string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/?device_id=" + deviceId +
		"&role=data&session_id=" + sessionId
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial data for %s: %v", deviceId, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// readJSONWithTimeout reads one text frame and unmarshals it, skipping any
// "ping" keepalives, failing the test if nothing arrives within d.
func readJSONWithTimeout(t *testing.T, conn *websocket.Conn, d time.Duration) map[string]interface{} {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		conn.SetReadDeadline(deadline)
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read json: %v", err)
		}
		var msg map[string]interface{}
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if msg["type"] == "ping" {
			continue
		}
		return msg
	}
}

func TestWelcomeAndPeerJoinedIncludeProtocolVersion(t *testing.T) {
	_, srv := newTestHub(t)

	a := dialControl(t, srv, "device-a")
	welcomeA := readJSONWithTimeout(t, a, 2*time.Second)
	if welcomeA["type"] != "welcome" {
		t.Fatalf("expected welcome, got %v", welcomeA["type"])
	}

	b := dialControl(t, srv, "device-b")
	welcomeB := readJSONWithTimeout(t, b, 2*time.Second)
	peers, _ := welcomeB["peers"].([]interface{})
	if len(peers) != 1 {
		t.Fatalf("expected 1 peer in welcome, got %d", len(peers))
	}
	peerA := peers[0].(map[string]interface{})
	if peerA["device_id"] != "device-a" {
		t.Fatalf("expected device-a in peer list, got %v", peerA["device_id"])
	}
	if pv, ok := peerA["protocol_version"].(float64); !ok || int(pv) != protocolVersion {
		t.Fatalf("expected protocol_version=%d in welcome peer entry, got %v", protocolVersion, peerA["protocol_version"])
	}

	// device-a should receive a peer_joined for device-b with protocol_version too.
	joined := readJSONWithTimeout(t, a, 2*time.Second)
	if joined["type"] != "peer_joined" || joined["device_id"] != "device-b" {
		t.Fatalf("expected peer_joined for device-b, got %v", joined)
	}
	if pv, ok := joined["protocol_version"].(float64); !ok || int(pv) != protocolVersion {
		t.Fatalf("expected protocol_version=%d in peer_joined, got %v", protocolVersion, joined["protocol_version"])
	}
}

func TestDataConnectionDoesNotEvictControl(t *testing.T) {
	h, srv := newTestHub(t)

	a := dialControl(t, srv, "device-a")
	readJSONWithTimeout(t, a, 2*time.Second) // welcome

	b := dialControl(t, srv, "device-b")
	readJSONWithTimeout(t, b, 2*time.Second) // b's welcome
	readJSONWithTimeout(t, a, 2*time.Second) // a sees peer_joined for b

	// Open a role=data connection for device-a. This must NOT evict device-a's
	// control connection (the bug this design specifically avoids).
	dataConn := dialData(t, srv, "device-a", "11111111-1111-1111-1111-111111111111")
	time.Sleep(100 * time.Millisecond) // let the hub's run() goroutine process registration
	_ = dataConn

	// Prove device-a's control connection is still alive and routable: have
	// device-b send it a targeted message and confirm device-a's control
	// socket (not the data connection) receives it.
	msg := map[string]interface{}{"type": "clipboard", "to_device_id": "device-a", "text": "still-alive"}
	raw, _ := json.Marshal(msg)
	if err := b.WriteMessage(websocket.TextMessage, raw); err != nil {
		t.Fatalf("write from b: %v", err)
	}
	got := readJSONWithTimeout(t, a, 2*time.Second)
	if got["type"] != "clipboard" || got["text"] != "still-alive" {
		t.Fatalf("device-a's control connection did not receive the message — was it evicted? got %v", got)
	}

	// Also verify the hub's internal bookkeeping: device-a is still in
	// h.clients (control), AND has exactly one entry in h.dataConns.
	if _, ok := h.clients["device-a"]; !ok {
		t.Fatalf("device-a missing from h.clients — control connection was evicted")
	}
	if got := len(h.dataConns["device-a"]); got != 1 {
		t.Fatalf("expected 1 data connection registered for device-a, got %d", got)
	}
}

func TestSessionHandshakeAndBinaryRouting(t *testing.T) {
	_, srv := newTestHub(t)
	sessionId := "22222222-2222-2222-2222-222222222222" // 36 chars

	a := dialControl(t, srv, "sender")
	readJSONWithTimeout(t, a, 2*time.Second) // welcome

	b := dialControl(t, srv, "receiver")
	readJSONWithTimeout(t, b, 2*time.Second) // welcome
	readJSONWithTimeout(t, a, 2*time.Second) // peer_joined for receiver

	// sender -> transfer_session_request -> receiver
	req := map[string]interface{}{
		"type": "transfer_session_request", "to_device_id": "receiver",
		"session_id": sessionId,
		"manifest": map[string]interface{}{
			"files": []interface{}{
				map[string]interface{}{"relative_path": "photo.png", "size": float64(1024)},
			},
		},
	}
	rawReq, _ := json.Marshal(req)
	if err := a.WriteMessage(websocket.TextMessage, rawReq); err != nil {
		t.Fatalf("write request: %v", err)
	}
	gotReq := readJSONWithTimeout(t, b, 2*time.Second)
	if gotReq["type"] != "transfer_session_request" || gotReq["session_id"] != sessionId {
		t.Fatalf("receiver did not get transfer_session_request, got %v", gotReq)
	}
	if gotReq["from_id"] != "sender" {
		t.Fatalf("expected from_id=sender tagged on forward, got %v", gotReq["from_id"])
	}

	// receiver opens a data connection, then accepts.
	receiverData := dialData(t, srv, "receiver", sessionId)
	time.Sleep(100 * time.Millisecond)

	resp := map[string]interface{}{
		"type": "transfer_session_response", "to_device_id": "sender",
		"session_id": sessionId, "status": "ok",
	}
	rawResp, _ := json.Marshal(resp)
	if err := b.WriteMessage(websocket.TextMessage, rawResp); err != nil {
		t.Fatalf("write response: %v", err)
	}
	gotResp := readJSONWithTimeout(t, a, 2*time.Second)
	if gotResp["status"] != "ok" {
		t.Fatalf("sender did not get ok response, got %v", gotResp)
	}

	// sender streams a binary block over ITS OWN data connection.
	senderData := dialData(t, srv, "sender", sessionId)
	time.Sleep(100 * time.Millisecond)

	frame := append([]byte(sessionId), []byte("PAYLOAD-BYTES-HERE")...)
	if err := senderData.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	receiverData.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, gotFrame, err := receiverData.ReadMessage()
	if err != nil {
		t.Fatalf("receiver data connection did not get the frame: %v", err)
	}
	if string(gotFrame) != string(frame) {
		t.Fatalf("frame mismatch: got %q want %q", gotFrame, frame)
	}

	// transfer_session_complete clears routing.
	complete := map[string]interface{}{
		"type": "transfer_session_complete", "to_device_id": "sender",
		"session_id": sessionId, "success": true,
	}
	rawComplete, _ := json.Marshal(complete)
	if err := b.WriteMessage(websocket.TextMessage, rawComplete); err != nil {
		t.Fatalf("write complete: %v", err)
	}
	gotComplete := readJSONWithTimeout(t, a, 2*time.Second)
	if gotComplete["success"] != true {
		t.Fatalf("expected success=true on complete, got %v", gotComplete)
	}
}

func TestPickDataConnRoundRobin(t *testing.T) {
	h := &Hub{
		dataConns:   make(map[string][]*dataClient),
		dataRRIndex: make(map[string]int),
	}
	c1 := &dataClient{deviceId: "d1"}
	c2 := &dataClient{deviceId: "d1"}
	h.dataConns["d1"] = []*dataClient{c1, c2}

	first := h.pickDataConn("d1")
	second := h.pickDataConn("d1")
	third := h.pickDataConn("d1")
	if first != c1 || second != c2 || third != c1 {
		t.Fatalf("expected round-robin c1,c2,c1 — got %p,%p,%p (c1=%p c2=%p)", first, second, third, c1, c2)
	}

	if h.pickDataConn("no-such-device") != nil {
		t.Fatalf("expected nil for a device with no data connections")
	}
}

func TestTrySendDataDoesNotBlockOnFullBuffer(t *testing.T) {
	dc := &dataClient{deviceId: "d1", send: make(chan []byte, 1), lastActivity: time.Now()}
	dc.send <- []byte("already-queued") // fill the only slot

	done := make(chan struct{})
	go func() {
		trySendData(dc, []byte("second-frame"))
		close(done)
	}()

	select {
	case <-done:
		// trySendData must return immediately (offloading the retry to its
		// own goroutine) rather than blocking the caller on the full channel.
	case <-time.After(1 * time.Second):
		t.Fatal("trySendData blocked the caller instead of returning immediately")
	}
}
