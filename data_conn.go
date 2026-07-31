package main

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxDataConnsPerDevice = 16 // system safety cap — no license-tier gating
	dataConnIdleTimeout   = 60 * time.Second
	dataSendBufferSize    = 512
	dataSendRetryTimeout  = 5 * time.Second
)

// dataClient is one `role=data` connection — used purely for parallel ETPv2
// binary block streaming (see FrameCodec.encodeRelay on the Dart side: each
// frame is [36B session_id ASCII][9B header][data], and this relay only ever
// reads the 36-byte prefix to route — the header/payload are opaque to it).
//
// A data connection is NEVER registered in Hub.clients/presence, so opening
// one can never trigger the control-connection takeover path in run(). Many
// can be open per device at once; one dying just means its share of blocks
// gets retried over another (the client's work-stealing queue handles that).
type dataClient struct {
	conn     *websocket.Conn
	deviceId string
	send     chan []byte

	mu sync.Mutex
	// lastActivity is updated on BOTH inbound reads and outbound sends. A
	// data connection used purely to deliver blocks to a receiver never
	// receives anything, so tracking only reads (as the control connection
	// does) would time out an actively-delivering connection — this bit
	// bidirectional tracking is the fix for that.
	lastActivity time.Time
}

func (d *dataClient) touch() {
	d.mu.Lock()
	d.lastActivity = time.Now()
	d.mu.Unlock()
}

func (d *dataClient) idleFor() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return time.Since(d.lastActivity)
}

// dataRegisterMsg is sent to Hub.registerData; result reports whether the
// device was under maxDataConnsPerDevice (false = caller must reject/close).
type dataRegisterMsg struct {
	client *dataClient
	result chan bool
}

// serveDataWS upgrades a `role=data` connection. Requires the same org API
// key as a control connection (checked by the caller in ServeWS before this
// is reached) but is registered in a wholly separate table.
func (h *Hub) serveDataWS(w http.ResponseWriter, r *http.Request, deviceId string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[hub/data] upgrade error for device=%s: %v", deviceId, err)
		return
	}
	conn.SetReadLimit(maxMessageSize)

	dc := &dataClient{
		conn:         conn,
		deviceId:     deviceId,
		send:         make(chan []byte, dataSendBufferSize),
		lastActivity: time.Now(),
	}

	result := make(chan bool, 1)
	h.registerData <- dataRegisterMsg{client: dc, result: result}
	if !<-result {
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(4011, "too many data connections"),
			time.Now().Add(writeWait),
		)
		conn.Close()
		return
	}

	go h.dataWritePump(dc)
	h.dataReadPump(dc) // blocks; unregisters on return
}

// dataReadPump reads binary block frames and routes them exactly like a
// control connection's binary frames (same routeBin channel, same
// transfer_id-prefix routing in handleBinary) — a data connection is
// indistinguishable to the routing logic once a frame is in flight. Any
// idle-timeout close here is legitimate: if THIS connection is genuinely
// receiving nothing AND sending nothing (see dataWritePump's touch on
// send), it really is dead or unused.
func (h *Hub) dataReadPump(dc *dataClient) {
	defer func() {
		h.unregisterData <- dc
	}()

	dc.conn.SetReadDeadline(time.Now().Add(dataConnIdleTimeout))

	for {
		msgType, payload, err := dc.conn.ReadMessage()
		if err != nil {
			return
		}
		dc.touch()
		dc.conn.SetReadDeadline(time.Now().Add(dataConnIdleTimeout))

		if msgType != websocket.BinaryMessage || len(payload) <= transferIDLen {
			continue // data connections carry block frames only
		}
		msg := make([]byte, len(payload))
		copy(msg, payload)
		select {
		case h.routeBin <- binaryMsg{senderDeviceId: dc.deviceId, payload: msg}:
		default:
		}
	}
}

func (h *Hub) dataWritePump(dc *dataClient) {
	defer dc.conn.Close()
	for msg := range dc.send {
		dc.conn.SetWriteDeadline(time.Now().Add(writeWait))
		if err := dc.conn.WriteMessage(websocket.BinaryMessage, msg); err != nil {
			return
		}
		dc.touch()
	}
	_ = dc.conn.WriteMessage(websocket.CloseMessage, []byte{})
}

// trySendData delivers a frame to a data connection without blocking the
// hub's single dispatch goroutine (run()). A momentarily-full send buffer
// gets one bounded retry on a background goroutine rather than an instant
// connection kill: transient backpressure (a receiver briefly behind the
// sender under real, asymmetric network conditions) is normal and must not
// be treated as a dead peer — killing the connection on the first full
// buffer was the root cause of a real production failure (a 1.2GB transfer
// dying at ~128MB with no warning). Only a connection still stuck after
// dataSendRetryTimeout is actually treated as dead.
func trySendData(dc *dataClient, b []byte) {
	select {
	case dc.send <- b:
	default:
		go func() {
			select {
			case dc.send <- b:
			case <-time.After(dataSendRetryTimeout):
				log.Printf("[hub/data] send timeout for device=%s, closing", dc.deviceId)
				dc.conn.Close()
			}
		}()
	}
}
