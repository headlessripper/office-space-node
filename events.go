package main

import "sync"

// NodeEvent is an internal event emitted by the relay (device connect/disconnect,
// transfers, etc.) that workflows can trigger on.
type NodeEvent struct {
	Type string                 `json:"type"` // e.g. "device.connected", "device.disconnected"
	Data map[string]interface{} `json:"data"`
}

// EventBus is a tiny in-process pub/sub used to feed relay events into the
// workflow engine without coupling the hub to it directly.
type EventBus struct {
	mu   sync.RWMutex
	subs []func(NodeEvent)
}

func newEventBus() *EventBus { return &EventBus{} }

func (e *EventBus) Subscribe(fn func(NodeEvent)) {
	e.mu.Lock()
	e.subs = append(e.subs, fn)
	e.mu.Unlock()
}

func (e *EventBus) Emit(ev NodeEvent) {
	e.mu.RLock()
	subs := make([]func(NodeEvent), len(e.subs))
	copy(subs, e.subs)
	e.mu.RUnlock()
	for _, fn := range subs {
		go fn(ev)
	}
}

// nodeEvents is the process-wide event bus. It is created in main() before the
// hub starts. emitNodeEvent is the nil-safe helper the hub calls.
var nodeEvents *EventBus

func emitNodeEvent(evType string, data map[string]interface{}) {
	if nodeEvents == nil {
		return
	}
	nodeEvents.Emit(NodeEvent{Type: evType, Data: data})
}
