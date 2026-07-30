package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Data model

// Service is an external system the node can call as part of a workflow - any
// HTTP/REST endpoint (Slack webhook, a CRM, an internal microservice, ...).
type Service struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"` // "http" | "webhook" | custom label
	BaseURL     string            `json:"baseUrl"`
	AuthHeader  string            `json:"authHeader"` // e.g. "Authorization"
	AuthValue   string            `json:"authValue"`  // e.g. "Bearer xyz"
	Headers     map[string]string `json:"headers"`    // extra default headers
	Description string            `json:"description"`
	CreatedAt   int64             `json:"createdAt"`
	UpdatedAt   int64             `json:"updatedAt"`
}

// WorkflowTrigger describes how a workflow starts.
type WorkflowTrigger struct {
	Type            string `json:"type"`            // "manual" | "event" | "schedule" | "webhook"
	Event           string `json:"event"`           // for event: "device.connected" | "device.disconnected"
	IntervalSeconds int    `json:"intervalSeconds"` // for schedule
	WebhookPath     string `json:"webhookPath"`     // for webhook: POST /api/hooks/{path}
}

// WorkflowNode is a single step. Trigger nodes seed context; action nodes call a
// Service over HTTP.
type WorkflowNode struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"` // "trigger" | "action"
	Title     string            `json:"title"`
	ServiceID string            `json:"serviceId"`
	Method    string            `json:"method"` // GET|POST|PUT|DELETE|PATCH
	Path      string            `json:"path"`   // appended to service BaseURL, templated
	Body      string            `json:"body"`   // templated request body
	Headers   map[string]string `json:"headers"`
	Position  Position          `json:"position"`
}

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type WorkflowConnectionEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Workflow is a graph of nodes + connections with a trigger.
type Workflow struct {
	ID          string                   `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Enabled     bool                     `json:"enabled"`
	Trigger     WorkflowTrigger          `json:"trigger"`
	Nodes       []WorkflowNode           `json:"nodes"`
	Connections []WorkflowConnectionEdge `json:"connections"`
	CreatedAt   int64                    `json:"createdAt"`
	UpdatedAt   int64                    `json:"updatedAt"`
}

// RunStep records the outcome of one action node execution.
type RunStep struct {
	NodeID     string `json:"nodeId"`
	Title      string `json:"title"`
	Status     string `json:"status"` // "ok" | "error" | "skipped"
	HTTPStatus int    `json:"httpStatus"`
	Request    string `json:"request"`
	Response   string `json:"response"`
	Error      string `json:"error"`
	DurationMs int64  `json:"durationMs"`
}

// Run is one execution of a workflow.
type Run struct {
	ID         string    `json:"id"`
	WorkflowID string    `json:"workflowId"`
	Workflow   string    `json:"workflow"` // name snapshot
	Trigger    string    `json:"trigger"`  // how it started
	Status     string    `json:"status"`   // "ok" | "error" | "running"
	StartedAt  int64     `json:"startedAt"`
	FinishedAt int64     `json:"finishedAt"`
	Steps      []RunStep `json:"steps"`
}

// Store

// WorkflowStore owns all workflow/service/run state and persists it to JSON.
type WorkflowStore struct {
	mu        sync.RWMutex
	dir       string
	services  map[string]*Service
	workflows map[string]*Workflow
	runs      []*Run
	maxRuns   int
}

func newWorkflowStore(dir string) *WorkflowStore {
	s := &WorkflowStore{
		dir:       dir,
		services:  make(map[string]*Service),
		workflows: make(map[string]*Workflow),
		maxRuns:   200,
	}
	_ = os.MkdirAll(dir, 0o755)
	s.load()
	return s
}

func (s *WorkflowStore) file(name string) string { return filepath.Join(s.dir, name) }

func (s *WorkflowStore) load() {
	var svc []*Service
	if readJSONFile(s.file("services.json"), &svc) == nil {
		for _, x := range svc {
			s.services[x.ID] = x
		}
	}
	var wf []*Workflow
	if readJSONFile(s.file("workflows.json"), &wf) == nil {
		for _, x := range wf {
			s.workflows[x.ID] = x
		}
	}
	var runs []*Run
	if readJSONFile(s.file("runs.json"), &runs) == nil {
		s.runs = runs
	}
}

func (s *WorkflowStore) persistServices() {
	list := make([]*Service, 0, len(s.services))
	for _, v := range s.services {
		list = append(list, v)
	}
	writeJSONFile(s.file("services.json"), list)
}

func (s *WorkflowStore) persistWorkflows() {
	list := make([]*Workflow, 0, len(s.workflows))
	for _, v := range s.workflows {
		list = append(list, v)
	}
	writeJSONFile(s.file("workflows.json"), list)
}

func (s *WorkflowStore) persistRuns() { writeJSONFile(s.file("runs.json"), s.runs) }

// Services CRUD
func (s *WorkflowStore) ListServices() []*Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Service, 0, len(s.services))
	for _, v := range s.services {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

func (s *WorkflowStore) GetService(id string) (*Service, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.services[id]
	return v, ok
}

func (s *WorkflowStore) SaveService(in *Service) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if in.ID == "" {
		in.ID = "svc-" + randID()
		in.CreatedAt = now
	} else if existing, ok := s.services[in.ID]; ok {
		in.CreatedAt = existing.CreatedAt
	} else {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	if in.Kind == "" {
		in.Kind = "http"
	}
	s.services[in.ID] = in
	s.persistServices()
	return in
}

func (s *WorkflowStore) DeleteService(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.services[id]; !ok {
		return false
	}
	delete(s.services, id)
	s.persistServices()
	return true
}

// Workflows CRUD
func (s *WorkflowStore) ListWorkflows() []*Workflow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Workflow, 0, len(s.workflows))
	for _, v := range s.workflows {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

func (s *WorkflowStore) GetWorkflow(id string) (*Workflow, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.workflows[id]
	return v, ok
}

func (s *WorkflowStore) SaveWorkflow(in *Workflow) *Workflow {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if in.ID == "" {
		in.ID = "wf-" + randID()
		in.CreatedAt = now
	} else if existing, ok := s.workflows[in.ID]; ok {
		in.CreatedAt = existing.CreatedAt
	} else {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	if in.Nodes == nil {
		in.Nodes = []WorkflowNode{}
	}
	if in.Connections == nil {
		in.Connections = []WorkflowConnectionEdge{}
	}
	s.workflows[in.ID] = in
	s.persistWorkflows()
	return in
}

func (s *WorkflowStore) DeleteWorkflow(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.workflows[id]; !ok {
		return false
	}
	delete(s.workflows, id)
	s.persistWorkflows()
	return true
}

// Runs
func (s *WorkflowStore) ListRuns(workflowID string, limit int) []*Run {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Run, 0, len(s.runs))
	for i := len(s.runs) - 1; i >= 0; i-- {
		r := s.runs[i]
		if workflowID != "" && r.WorkflowID != workflowID {
			continue
		}
		out = append(out, r)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func (s *WorkflowStore) addRun(r *Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, r)
	if len(s.runs) > s.maxRuns {
		s.runs = s.runs[len(s.runs)-s.maxRuns:]
	}
	s.persistRuns()
}

// Engine

// WorkflowEngine executes workflows and wires up event/schedule/webhook triggers.
type WorkflowEngine struct {
	store  *WorkflowStore
	client *http.Client
}

func newWorkflowEngine(store *WorkflowStore) *WorkflowEngine {
	return &WorkflowEngine{
		store:  store,
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

// Start subscribes to node events and starts the schedule ticker.
func (e *WorkflowEngine) Start(ctx context.Context, bus *EventBus) {
	if bus != nil {
		bus.Subscribe(func(ev NodeEvent) {
			e.onEvent(ev)
		})
	}
	go e.scheduleLoop(ctx)
}

func (e *WorkflowEngine) onEvent(ev NodeEvent) {
	for _, wf := range e.store.ListWorkflows() {
		if !wf.Enabled || wf.Trigger.Type != "event" {
			continue
		}
		if wf.Trigger.Event != "" && wf.Trigger.Event != ev.Type {
			continue
		}
		e.Run(wf, "event:"+ev.Type, map[string]interface{}{"event": ev.Type, "data": ev.Data})
	}
}

func (e *WorkflowEngine) scheduleLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	lastRun := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, wf := range e.store.ListWorkflows() {
				if !wf.Enabled || wf.Trigger.Type != "schedule" || wf.Trigger.IntervalSeconds <= 0 {
					continue
				}
				last := lastRun[wf.ID]
				if now.Sub(last) >= time.Duration(wf.Trigger.IntervalSeconds)*time.Second {
					lastRun[wf.ID] = now
					wfCopy := wf
					go e.Run(wfCopy, "schedule", map[string]interface{}{"firedAt": now.UnixMilli()})
				}
			}
		}
	}
}

// RunByWebhook runs any enabled workflow whose trigger webhook path matches.
func (e *WorkflowEngine) RunByWebhook(path string, payload map[string]interface{}) int {
	count := 0
	for _, wf := range e.store.ListWorkflows() {
		if wf.Enabled && wf.Trigger.Type == "webhook" && wf.Trigger.WebhookPath == path {
			go e.Run(wf, "webhook:"+path, map[string]interface{}{"data": payload})
			count++
		}
	}
	return count
}

// Run executes a workflow synchronously and records a Run.
func (e *WorkflowEngine) Run(wf *Workflow, trigger string, triggerData map[string]interface{}) *Run {
	run := &Run{
		ID:         "run-" + randID(),
		WorkflowID: wf.ID,
		Workflow:   wf.Name,
		Trigger:    trigger,
		Status:     "running",
		StartedAt:  time.Now().UnixMilli(),
		Steps:      []RunStep{},
	}

	ctxData := map[string]interface{}{"trigger": triggerData}
	order := topoOrder(wf)
	failed := false

	for _, node := range order {
		if node.Type == "trigger" {
			continue
		}
		step := e.execNode(node, ctxData)
		run.Steps = append(run.Steps, step)
		if step.Status == "error" {
			failed = true
			break
		}
	}

	run.FinishedAt = time.Now().UnixMilli()
	if failed {
		run.Status = "error"
	} else {
		run.Status = "ok"
	}
	e.store.addRun(run)
	log.Printf("[workflow] ran %q (%s) → %s in %dms", wf.Name, trigger, run.Status,
		run.FinishedAt-run.StartedAt)
	return run
}

func (e *WorkflowEngine) execNode(node WorkflowNode, ctxData map[string]interface{}) RunStep {
	start := time.Now()
	step := RunStep{NodeID: node.ID, Title: node.Title, Status: "ok"}

	svc, ok := e.store.GetService(node.ServiceID)
	if !ok {
		step.Status = "error"
		step.Error = "service not found: " + node.ServiceID
		step.DurationMs = time.Since(start).Milliseconds()
		return step
	}

	method := strings.ToUpper(node.Method)
	if method == "" {
		method = http.MethodPost
	}
	url := strings.TrimRight(svc.BaseURL, "/") + "/" + strings.TrimLeft(renderTemplate(node.Path, ctxData), "/")
	if node.Path == "" {
		url = svc.BaseURL
	}
	body := renderTemplate(node.Body, ctxData)
	step.Request = method + " " + url

	req, err := http.NewRequest(method, url, bytes.NewReader([]byte(body)))
	if err != nil {
		step.Status = "error"
		step.Error = err.Error()
		step.DurationMs = time.Since(start).Milliseconds()
		return step
	}
	if body != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range svc.Headers {
		req.Header.Set(k, v)
	}
	if svc.AuthHeader != "" {
		req.Header.Set(svc.AuthHeader, svc.AuthValue)
	}
	for k, v := range node.Headers {
		req.Header.Set(k, renderTemplate(v, ctxData))
	}

	resp, err := e.client.Do(req)
	if err != nil {
		step.Status = "error"
		step.Error = err.Error()
		step.DurationMs = time.Since(start).Milliseconds()
		return step
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024))
	step.HTTPStatus = resp.StatusCode
	step.Response = string(respBody)
	step.DurationMs = time.Since(start).Milliseconds()
	if resp.StatusCode >= 400 {
		step.Status = "error"
		step.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	// Expose this node's output to later nodes.
	out := map[string]interface{}{"status": resp.StatusCode, "body": string(respBody)}
	var parsed interface{}
	if json.Unmarshal(respBody, &parsed) == nil {
		out["json"] = parsed
	}
	ctxData[node.ID] = out
	return step
}

// topoOrder returns nodes in dependency order (Kahn's algorithm); falls back to
// declared order if the graph has a cycle.
func topoOrder(wf *Workflow) []WorkflowNode {
	byID := map[string]WorkflowNode{}
	indeg := map[string]int{}
	for _, n := range wf.Nodes {
		byID[n.ID] = n
		indeg[n.ID] = 0
	}
	adj := map[string][]string{}
	for _, c := range wf.Connections {
		if _, ok := byID[c.From]; !ok {
			continue
		}
		if _, ok := byID[c.To]; !ok {
			continue
		}
		adj[c.From] = append(adj[c.From], c.To)
		indeg[c.To]++
	}
	queue := []string{}
	for _, n := range wf.Nodes { // stable: iterate declared order
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	out := []WorkflowNode{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		out = append(out, byID[id])
		for _, nxt := range adj[id] {
			indeg[nxt]--
			if indeg[nxt] == 0 {
				queue = append(queue, nxt)
			}
		}
	}
	if len(out) != len(wf.Nodes) {
		return wf.Nodes // cycle - run in declared order
	}
	return out
}

// Templating: replace {{dot.path}} from the run context.

var tmplRe = regexp.MustCompile(`\{\{\s*([\w.\-\[\]]+)\s*\}\}`)

func renderTemplate(tmpl string, ctx map[string]interface{}) string {
	if tmpl == "" || !strings.Contains(tmpl, "{{") {
		return tmpl
	}
	return tmplRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		sub := tmplRe.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		if v, ok := resolvePath(ctx, sub[1]); ok {
			switch vv := v.(type) {
			case string:
				return vv
			default:
				b, _ := json.Marshal(vv)
				return string(b)
			}
		}
		return ""
	})
}

func resolvePath(root interface{}, path string) (interface{}, bool) {
	cur := root
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// JSON file helpers

func readJSONFile(path string, out interface{}) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func writeJSONFile(path string, v interface{}) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Printf("[workflow] marshal %s: %v", path, err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		log.Printf("[workflow] write %s: %v", path, err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("[workflow] rename %s: %v", path, err)
	}
}

func randID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano())[:12]
}
