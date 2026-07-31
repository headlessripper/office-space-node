package main

import (
	"sort"
	"sync"
	"time"
)

// TransferRecord is the metadata the node captures for a single file transfer
// that flows through the relay.
type TransferRecord struct {
	ID           string `json:"id"`
	From         string `json:"from"`
	To           string `json:"to"`
	Name         string `json:"name"`
	DeclaredSize int64  `json:"declaredSize"`
	Bytes        int64  `json:"bytes"`
	Frames       int64  `json:"frames"`
	Status       string `json:"status"` // requested | active | complete
	StartedAt    int64  `json:"startedAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// DeviceStat aggregates traffic attributed to one sending device.
type DeviceStat struct {
	DeviceID  string `json:"deviceId"`
	Bytes     int64  `json:"bytes"`
	Transfers int64  `json:"transfers"`
	Messages  int64  `json:"messages"`
}

// Analytics accumulates relay traffic statistics: transfer counts, bytes moved,
// message counts by type, per device totals, and a rolling list of recent
// transfers with their metadata. All access is mutex guarded.
type Analytics struct {
	mu             sync.Mutex
	startedAt      time.Time
	totalTransfers int64
	completed      int64
	totalBytes     int64
	totalFrames    int64
	totalMessages  int64
	byType         map[string]int64
	active         map[string]*TransferRecord
	recent         []*TransferRecord
	perDevice      map[string]*DeviceStat
	maxRecent      int
}

func newAnalytics() *Analytics {
	return &Analytics{
		startedAt: time.Now(),
		byType:    make(map[string]int64),
		active:    make(map[string]*TransferRecord),
		perDevice: make(map[string]*DeviceStat),
		maxRecent: 100,
	}
}

func (a *Analytics) device(id string) *DeviceStat {
	d, ok := a.perDevice[id]
	if !ok {
		d = &DeviceStat{DeviceID: id}
		a.perDevice[id] = d
	}
	return d
}

// RecordRequest is called when a transfer_request is seen. It captures the
// transfer's metadata (name, declared size) and marks it as requested.
func (a *Analytics) RecordRequest(tid, from, to, name string, size int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().UnixMilli()
	rec := a.active[tid]
	if rec == nil {
		rec = &TransferRecord{ID: tid, StartedAt: now}
		a.active[tid] = rec
		a.totalTransfers++
		a.device(from).Transfers++
	}
	rec.From = from
	rec.To = to
	if name != "" {
		rec.Name = name
	}
	if size > 0 {
		rec.DeclaredSize = size
	}
	rec.Status = "requested"
	rec.UpdatedAt = now
}

// RecordBytes attributes binary frame bytes to a transfer and its sender.
func (a *Analytics) RecordBytes(tid, from string, n int) {
	if n <= 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().UnixMilli()
	a.totalBytes += int64(n)
	a.totalFrames++
	a.device(from).Bytes += int64(n)
	rec := a.active[tid]
	if rec == nil {
		rec = &TransferRecord{ID: tid, From: from, StartedAt: now}
		a.active[tid] = rec
	}
	rec.Bytes += int64(n)
	rec.Frames++
	rec.Status = "active"
	rec.UpdatedAt = now
}

// RecordComplete finalises a transfer, moving it into the recent list.
func (a *Analytics) RecordComplete(tid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.active[tid]
	if rec == nil {
		return
	}
	delete(a.active, tid)
	rec.Status = "complete"
	rec.UpdatedAt = time.Now().UnixMilli()
	a.completed++
	a.recent = append(a.recent, rec)
	if len(a.recent) > a.maxRecent {
		a.recent = a.recent[len(a.recent)-a.maxRecent:]
	}
}

// RecordMessage counts a routed non transfer message by type.
func (a *Analytics) RecordMessage(msgType, from string) {
	if msgType == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.totalMessages++
	a.byType[msgType]++
	a.device(from).Messages++
}

// Totals returns cumulative counters cheaply for the metrics sampler.
func (a *Analytics) Totals() (bytes, transfers, messages int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.totalBytes, a.totalTransfers, a.totalMessages
}

// Snapshot returns a JSON friendly view of all analytics for the API.
func (a *Analytics) Snapshot() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()

	byType := make(map[string]int64, len(a.byType))
	for k, v := range a.byType {
		byType[k] = v
	}

	top := make([]*DeviceStat, 0, len(a.perDevice))
	for _, d := range a.perDevice {
		top = append(top, d)
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Bytes > top[j].Bytes })
	if len(top) > 10 {
		top = top[:10]
	}

	recent := make([]*TransferRecord, 0, len(a.recent)+len(a.active))
	for _, r := range a.active {
		recent = append(recent, r)
	}
	recent = append(recent, a.recent...)
	sort.Slice(recent, func(i, j int) bool { return recent[i].UpdatedAt > recent[j].UpdatedAt })
	if len(recent) > 50 {
		recent = recent[:50]
	}

	return map[string]any{
		"startedAt":          a.startedAt.UnixMilli(),
		"uptimeSeconds":      int64(time.Since(a.startedAt).Seconds()),
		"totalTransfers":     a.totalTransfers,
		"completedTransfers": a.completed,
		"activeTransfers":    len(a.active),
		"totalBytes":         a.totalBytes,
		"totalFrames":        a.totalFrames,
		"totalMessages":      a.totalMessages,
		"messagesByType":     byType,
		"topDevices":         top,
		"recentTransfers":    recent,
	}
}

// analyticsStore is the process wide collector. Created in main() before the
// hub starts routing. The record helpers below are nil safe so the hub can call
// them unconditionally.
var analyticsStore *Analytics

func analyticsRequest(tid, from, to, name string, size int64) {
	if analyticsStore != nil {
		analyticsStore.RecordRequest(tid, from, to, name, size)
	}
}

func analyticsBytes(tid, from string, n int) {
	if analyticsStore != nil {
		analyticsStore.RecordBytes(tid, from, n)
	}
}

func analyticsComplete(tid string) {
	if analyticsStore != nil {
		analyticsStore.RecordComplete(tid)
	}
}

func analyticsMessage(msgType, from string) {
	if analyticsStore != nil {
		analyticsStore.RecordMessage(msgType, from)
	}
}
