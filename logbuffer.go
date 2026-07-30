package main

import (
	"strings"
	"sync"
	"time"
)

// LogEntry is a single captured log line exposed to the Enclave Node Space UI.
type LogEntry struct {
	ID    int64  `json:"id"`
	TS    int64  `json:"ts"` // unix millis
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

// LogBuffer is an in-memory ring buffer that captures everything written to the
// standard logger, so the web UI can show live logs and export a debug bundle.
// It also fans out new lines to SSE subscribers.
type LogBuffer struct {
	mu      sync.RWMutex
	entries []LogEntry
	max     int
	nextID  int64
	subs    map[int]chan LogEntry
	subSeq  int
	partial strings.Builder
}

func newLogBuffer(max int) *LogBuffer {
	return &LogBuffer{
		entries: make([]LogEntry, 0, max),
		max:     max,
		subs:    make(map[int]chan LogEntry),
	}
}

// Write satisfies io.Writer so the buffer can be attached to log.SetOutput via
// an io.MultiWriter. Lines are split on newlines; partial writes are buffered.
func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	b.partial.Write(p)
	text := b.partial.String()
	b.partial.Reset()

	lines := strings.Split(text, "\n")
	// The last element is the (possibly empty) trailing partial line.
	for i := 0; i < len(lines)-1; i++ {
		line := strings.TrimRight(lines[i], "\r")
		if line == "" {
			continue
		}
		b.appendLocked(line)
	}
	b.partial.WriteString(lines[len(lines)-1])
	b.mu.Unlock()
	return len(p), nil
}

func (b *LogBuffer) appendLocked(line string) {
	b.nextID++
	e := LogEntry{
		ID:    b.nextID,
		TS:    time.Now().UnixMilli(),
		Level: inferLevel(line),
		Msg:   line,
	}
	if len(b.entries) >= b.max {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = e
	} else {
		b.entries = append(b.entries, e)
	}
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default: // drop if a slow subscriber's buffer is full
		}
	}
}

// Recent returns up to limit of the most recent entries (oldest first).
func (b *LogBuffer) Recent(limit int) []LogEntry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if limit <= 0 || limit > len(b.entries) {
		limit = len(b.entries)
	}
	out := make([]LogEntry, limit)
	copy(out, b.entries[len(b.entries)-limit:])
	return out
}

// Subscribe registers an SSE listener. The returned cancel func must be called
// to release the subscription.
func (b *LogBuffer) Subscribe() (<-chan LogEntry, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := b.subSeq
	b.subSeq++
	ch := make(chan LogEntry, 64)
	b.subs[id] = ch
	return ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if c, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(c)
		}
	}
}

func inferLevel(line string) string {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "error") || strings.Contains(l, "fail") ||
		strings.Contains(l, "fatal") || strings.Contains(l, "panic"):
		return "error"
	case strings.Contains(l, "warn") || strings.Contains(l, "retry") ||
		strings.Contains(l, "revoked") || strings.Contains(l, "kick"):
		return "warn"
	default:
		return "info"
	}
}
