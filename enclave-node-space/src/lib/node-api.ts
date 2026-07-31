// Typed client for the Office Space Node control API (/api/* on the management
// port, proxied in dev). Every screen in Enclave Node Space is backed by these
// calls. There is no mock data.

export interface NodeStatus {
  nodeId: string;
  mode: "primary" | "branch";
  version: string;
  host: string;
  port: number;
  mgmtPort: number;
  uptimeSeconds: number;
  connectedDevices: number;
  orgName: string;
  plan: string;
  licenseMode: string;
  startedAt: number;
  cpuPercent: number;
  memMB: number;
  memTotalMB: number;
  goroutines: number;
}

export interface MetricSample {
  ts: number;
  cpuPercent: number;
  memMB: number;
  memTotalMB: number;
  devices: number;
  goroutines: number;
  bytes: number;
  transfers: number;
  messages: number;
}

export interface MetricsResponse {
  latest: MetricSample;
  history: MetricSample[];
}

export interface ConnectionInfo {
  device_id: string;
  platform: string;
  name: string;
  connected_at: string;
}

export interface TransferRecord {
  id: string;
  from: string;
  to: string;
  name: string;
  declaredSize: number;
  bytes: number;
  frames: number;
  status: "requested" | "active" | "complete";
  startedAt: number;
  updatedAt: number;
}

export interface DeviceStat {
  deviceId: string;
  bytes: number;
  transfers: number;
  messages: number;
}

export interface AnalyticsSnapshot {
  startedAt: number;
  uptimeSeconds: number;
  totalTransfers: number;
  completedTransfers: number;
  activeTransfers: number;
  totalBytes: number;
  totalFrames: number;
  totalMessages: number;
  messagesByType: Record<string, number>;
  topDevices: DeviceStat[];
  recentTransfers: TransferRecord[];
}

export interface LogEntry {
  id: number;
  ts: number;
  level: "info" | "warn" | "error";
  msg: string;
}

export interface NodeConfigPayload {
  orgKey: string;
  adminKey: string;
  mode: "primary" | "branch";
  primaryUrl: string;
  host: string;
  port: number;
  mgmtPort: number;
  apiUrl: string;
  licenseFile: string;
  nodeIdFile: string;
}

export interface Service {
  id: string;
  name: string;
  kind: string;
  baseUrl: string;
  authHeader: string;
  authValue: string;
  headers: Record<string, string> | null;
  description: string;
  createdAt: number;
  updatedAt: number;
}

export interface WorkflowTrigger {
  type: "manual" | "event" | "schedule" | "webhook";
  event: string;
  intervalSeconds: number;
  webhookPath: string;
}

export interface WorkflowNode {
  id: string;
  type: "trigger" | "action";
  title: string;
  serviceId: string;
  method: string;
  path: string;
  body: string;
  headers: Record<string, string> | null;
  position: { x: number; y: number };
}

export interface WorkflowEdge {
  from: string;
  to: string;
}

export interface Workflow {
  id: string;
  name: string;
  description: string;
  enabled: boolean;
  trigger: WorkflowTrigger;
  nodes: WorkflowNode[];
  connections: WorkflowEdge[];
  createdAt: number;
  updatedAt: number;
}

export interface RunStep {
  nodeId: string;
  title: string;
  status: "ok" | "error" | "skipped";
  httpStatus: number;
  request: string;
  response: string;
  error: string;
  durationMs: number;
}

export interface Run {
  id: string;
  workflowId: string;
  workflow: string;
  trigger: string;
  status: "ok" | "error" | "running";
  startedAt: number;
  finishedAt: number;
  steps: RunStep[];
}

// In the Vite dev server the /api proxy handles cross-origin. In the packaged
// desktop app (or any static build) the renderer talks to the node's management
// API directly; the node sends permissive CORS headers so this is allowed.
let apiBase = import.meta.env.DEV ? "/api" : "http://127.0.0.1:47826/api";

export function setApiBase(base: string) {
  apiBase = base.replace(/\/$/, "");
}

export function getApiBase() {
  return apiBase;
}

// The admin key is required on mutating requests (X-Admin-Key). It's held in
// localStorage so it persists, and set from the Settings screen.
const ADMIN_KEY_STORAGE = "enclave.admin.key";

export function getAdminKey(): string {
  try {
    return window.localStorage.getItem(ADMIN_KEY_STORAGE) ?? "";
  } catch {
    return "";
  }
}

export function setAdminKey(key: string) {
  try {
    window.localStorage.setItem(ADMIN_KEY_STORAGE, key);
  } catch {
    /* ignore */
  }
}

async function req<T>(
  method: string,
  path: string,
  body?: unknown,
  timeoutMs = 8000,
): Promise<T> {
  const controller = new AbortController();
  const t = setTimeout(() => controller.abort(), timeoutMs);
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET") {
    const k = getAdminKey();
    if (k) headers["X-Admin-Key"] = k;
  }
  try {
    const res = await fetch(apiBase + path, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal: controller.signal,
    });
    if (!res.ok) {
      let msg = `${res.status} ${res.statusText}`;
      try {
        const j = await res.json();
        if (j?.error) msg = j.error;
      } catch {
        /* non-json */
      }
      throw new Error(msg);
    }
    if (res.status === 204) return undefined as T;
    return (await res.json()) as T;
  } finally {
    clearTimeout(t);
  }
}

export const nodeApi = {
  status: () => req<NodeStatus>("GET", "/status"),
  metrics: () => req<MetricsResponse>("GET", "/metrics"),
  analytics: () => req<AnalyticsSnapshot>("GET", "/analytics"),
  connections: () => req<ConnectionInfo[]>("GET", "/connections"),
  kick: (id: string) => req("POST", `/connections/${encodeURIComponent(id)}/kick`),
  logs: (limit = 300) => req<LogEntry[]>("GET", `/logs?limit=${limit}`),

  getConfig: () => req<NodeConfigPayload>("GET", "/config"),
  saveConfig: (c: NodeConfigPayload) =>
    req<{ ok: boolean; restartRequired: boolean; config: NodeConfigPayload }>(
      "PUT",
      "/config",
      c,
    ),
  restart: () => req<{ ok: boolean }>("POST", "/control/restart"),

  listServices: () => req<Service[]>("GET", "/services"),
  saveService: (s: Partial<Service>) =>
    s.id
      ? req<Service>("PUT", `/services/${s.id}`, s)
      : req<Service>("POST", "/services", s),
  deleteService: (id: string) => req("DELETE", `/services/${id}`),

  listWorkflows: () => req<Workflow[]>("GET", "/workflows"),
  saveWorkflow: (w: Partial<Workflow>) =>
    w.id
      ? req<Workflow>("PUT", `/workflows/${w.id}`, w)
      : req<Workflow>("POST", "/workflows", w),
  deleteWorkflow: (id: string) => req("DELETE", `/workflows/${id}`),
  runWorkflow: (id: string, payload: Record<string, unknown> = {}) =>
    req<Run>("POST", `/workflows/${id}/run`, payload),

  listRuns: (workflowId?: string, limit = 50) =>
    req<Run[]>(
      "GET",
      `/runs?limit=${limit}${workflowId ? `&workflowId=${workflowId}` : ""}`,
    ),
};

export function formatBytes(n: number, digits = 1): string {
  if (!n || n < 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  const v = n / Math.pow(1024, i);
  return `${v.toFixed(i === 0 ? 0 : digits)} ${units[i]}`;
}

export function formatUptime(seconds: number): string {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}
