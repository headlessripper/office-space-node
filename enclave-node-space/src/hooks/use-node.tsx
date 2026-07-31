import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { toast } from "sonner";
import {
  AnalyticsSnapshot,
  ConnectionInfo,
  LogEntry,
  MetricSample,
  NodeConfigPayload,
  NodeStatus,
  Run,
  Service,
  Workflow,
  getAdminKey,
  getApiBase,
  nodeApi,
  setAdminKey as persistAdminKey,
  setApiBase,
} from "@/lib/node-api";
import { desktop, isDesktop, type NodeProcState } from "@/lib/desktop";

export type LinkState = "online" | "offline" | "connecting";

interface NodeContextValue {
  status: NodeStatus | null;
  metrics: MetricSample[];
  analytics: AnalyticsSnapshot | null;
  connections: ConnectionInfo[];
  config: NodeConfigPayload | null;
  logs: LogEntry[];
  link: LinkState;
  lastError: string | null;

  services: Service[];
  workflows: Workflow[];

  refresh: () => void;
  kick: (deviceId: string) => Promise<void>;

  saveConfig: (c: NodeConfigPayload, restart?: boolean) => Promise<void>;
  restart: () => Promise<void>;
  adminKey: string;
  setAdminKey: (k: string) => void;

  // Desktop-only node process control (undefined in the browser).
  desktop: boolean;
  nodeProc: NodeProcState | null;
  startNode: () => Promise<void>;
  stopNode: () => Promise<void>;

  reloadServices: () => Promise<void>;
  reloadWorkflows: () => Promise<void>;
  saveService: (s: Partial<Service>) => Promise<Service>;
  deleteService: (id: string) => Promise<void>;
  saveWorkflow: (w: Partial<Workflow>) => Promise<Workflow>;
  deleteWorkflow: (id: string) => Promise<void>;
  runWorkflow: (id: string) => Promise<Run>;
  listRuns: (workflowId?: string) => Promise<Run[]>;
}

const NodeContext = createContext<NodeContextValue | null>(null);

export function NodeProvider({ children }: { children: React.ReactNode }) {
  const [status, setStatus] = useState<NodeStatus | null>(null);
  const [metrics, setMetrics] = useState<MetricSample[]>([]);
  const [analytics, setAnalytics] = useState<AnalyticsSnapshot | null>(null);
  const [connections, setConnections] = useState<ConnectionInfo[]>([]);
  const [config, setConfig] = useState<NodeConfigPayload | null>(null);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [link, setLink] = useState<LinkState>("connecting");
  const [lastError, setLastError] = useState<string | null>(null);
  const [services, setServices] = useState<Service[]>([]);
  const [workflows, setWorkflows] = useState<Workflow[]>([]);
  const [adminKey, setAdminKeyState] = useState<string>(() => getAdminKey());
  const [nodeProc, setNodeProc] = useState<NodeProcState | null>(null);

  const pollRef = useRef<ReturnType<typeof setInterval>>();
  const esRef = useRef<EventSource | null>(null);
  const logPollRef = useRef<ReturnType<typeof setInterval>>();
  const logIdRef = useRef(0);

  const setAdminKey = useCallback((k: string) => {
    persistAdminKey(k);
    setAdminKeyState(k);
  }, []);

  const poll = useCallback(async () => {
    try {
      const [s, m, c] = await Promise.all([
        nodeApi.status(),
        nodeApi.metrics(),
        nodeApi.connections(),
      ]);
      setStatus(s);
      setMetrics(m.history);
      setConnections(c ?? []);
      setLink("online");
      setLastError(null);
    } catch (e) {
      setLink("offline");
      setLastError(e instanceof Error ? e.message : String(e));
    }
    // Analytics is fetched separately and best-effort, so a transient failure
    // never drops the whole dashboard to offline.
    try {
      setAnalytics(await nodeApi.analytics());
    } catch {
      /* keep last analytics snapshot */
    }
  }, []);

  const reloadServices = useCallback(async () => {
    try {
      setServices((await nodeApi.listServices()) ?? []);
    } catch {
      /* offline */
    }
  }, []);

  const reloadWorkflows = useCallback(async () => {
    try {
      setWorkflows((await nodeApi.listWorkflows()) ?? []);
    } catch {
      /* offline */
    }
  }, []);

  const loadConfig = useCallback(async () => {
    try {
      // In the desktop app read config from the local file (works even when the
      // node process is stopped); on the web read it from the node API.
      const c = desktop ? await desktop.config.get() : await nodeApi.getConfig();
      setConfig(c);
      // Auto-adopt the node's admin key so mutations work out of the box on a
      // trusted/private management port, unless the user already set one.
      if (!getAdminKey() && c.adminKey) {
        persistAdminKey(c.adminKey);
        setAdminKeyState(c.adminKey);
      }
    } catch {
      /* offline */
    }
  }, []);

  // Desktop bootstrap: point the API client at the node's real port and track
  // the managed node process state.
  useEffect(() => {
    if (!desktop) return;
    let disposeState = () => {};
    (async () => {
      try {
        const info = await desktop.appInfo();
        setApiBase(info.apiBase);
      } catch {
        /* keep default */
      }
      setNodeProc(await desktop.node.status());
      disposeState = desktop.node.onState((s) => setNodeProc(s));
    })();
    return () => disposeState();
  }, []);

  // Initial load + polling.
  useEffect(() => {
    void poll();
    void loadConfig();
    void reloadServices();
    void reloadWorkflows();
    pollRef.current = setInterval(poll, 3000);
    return () => {
      if (pollRef.current) clearInterval(pollRef.current);
    };
  }, [poll, loadConfig, reloadServices, reloadWorkflows]);

  // Logs.
  //
  // Desktop: read straight from the managed process's captured stdout/stderr so
  // startup failures and crashes are always visible, even when the node exits
  // before its HTTP log stream is up.
  // Web: the node's Server-Sent Events stream, with a polling fallback.
  useEffect(() => {
    const linesToEntries = (text: string): LogEntry[] => {
      const out: LogEntry[] = [];
      for (const line of text.split(/\r?\n/)) {
        if (!line.trim()) continue;
        const l = line.toLowerCase();
        const level: LogEntry["level"] =
          /error|fail|fatal|panic/.test(l)
            ? "error"
            : /warn|retry|revoked|kick/.test(l)
              ? "warn"
              : "info";
        out.push({ id: ++logIdRef.current, ts: Date.now(), level, msg: line });
      }
      return out;
    };

    if (desktop) {
      let disposed = false;
      (async () => {
        try {
          const tail = await desktop.node.logTail();
          if (!disposed) setLogs(linesToEntries(tail.join("\n")).slice(-500));
        } catch {
          /* none yet */
        }
      })();
      const dispose = desktop.node.onLog((chunk) => {
        setLogs((prev) => [...prev, ...linesToEntries(chunk)].slice(-500));
      });
      return () => {
        disposed = true;
        dispose();
      };
    }

    let closed = false;
    const startPolling = () => {
      if (logPollRef.current) return;
      logPollRef.current = setInterval(async () => {
        try {
          const l = await nodeApi.logs(300);
          setLogs(l);
        } catch {
          /* offline */
        }
      }, 3000);
    };

    try {
      const es = new EventSource(`${getApiBase()}/logs/stream`);
      esRef.current = es;
      es.onmessage = (ev) => {
        try {
          const entry: LogEntry = JSON.parse(ev.data);
          setLogs((prev) => [...prev.slice(-499), entry]);
        } catch {
          /* keepalive / non-json */
        }
      };
      es.onerror = () => {
        if (closed) return;
        es.close();
        esRef.current = null;
        startPolling();
      };
    } catch {
      startPolling();
    }

    return () => {
      closed = true;
      if (esRef.current) esRef.current.close();
      if (logPollRef.current) clearInterval(logPollRef.current);
    };
  }, []);

  const refresh = useCallback(() => {
    void poll();
    void reloadServices();
    void reloadWorkflows();
  }, [poll, reloadServices, reloadWorkflows]);

  const kick = useCallback(
    async (deviceId: string) => {
      try {
        await nodeApi.kick(deviceId);
        toast.success(`Device ${deviceId} disconnected.`);
        void poll();
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        toast.error(msg);
        throw e;
      }
    },
    [poll],
  );

  const saveConfig = useCallback(
    async (c: NodeConfigPayload, restart = false) => {
      if (desktop) {
        // Write straight to the config file so it works even when the node is
        // stopped, then bounce the managed process to apply.
        const saved = await desktop.config.set(c);
        setConfig(saved);
        if (c.adminKey) setAdminKey(c.adminKey);
        toast.success(restart ? "Saved. Restarting node..." : "Configuration saved.");
        if (restart) {
          setLink("connecting");
          setNodeProc(await desktop.node.restart());
        }
        return;
      }
      const res = await nodeApi.saveConfig(c);
      setConfig(res.config);
      if (c.adminKey) setAdminKey(c.adminKey);
      toast.success(
        restart ? "Saved. Restarting node..." : "Configuration saved.",
      );
      if (restart) await nodeApi.restart();
    },
    [setAdminKey],
  );

  const restart = useCallback(async () => {
    setLink("connecting");
    if (desktop) {
      setNodeProc(await desktop.node.restart());
      toast.info("Restarting node...");
      return;
    }
    await nodeApi.restart();
    toast.info("Restart requested. Reconnecting shortly...");
  }, []);

  const startNode = useCallback(async () => {
    if (!desktop) return;
    setLink("connecting");
    setNodeProc(await desktop.node.start());
    toast.info("Starting node...");
  }, []);

  const stopNode = useCallback(async () => {
    if (!desktop) return;
    setNodeProc(await desktop.node.stop());
    toast.info("Node stopped.");
  }, []);

  const saveService = useCallback(
    async (s: Partial<Service>) => {
      const saved = await nodeApi.saveService(s);
      await reloadServices();
      return saved;
    },
    [reloadServices],
  );

  const deleteService = useCallback(
    async (id: string) => {
      await nodeApi.deleteService(id);
      await reloadServices();
    },
    [reloadServices],
  );

  const saveWorkflow = useCallback(
    async (w: Partial<Workflow>) => {
      const saved = await nodeApi.saveWorkflow(w);
      await reloadWorkflows();
      return saved;
    },
    [reloadWorkflows],
  );

  const deleteWorkflow = useCallback(
    async (id: string) => {
      await nodeApi.deleteWorkflow(id);
      await reloadWorkflows();
    },
    [reloadWorkflows],
  );

  const runWorkflow = useCallback(async (id: string) => {
    const run = await nodeApi.runWorkflow(id);
    if (run.status === "ok") toast.success("Workflow ran successfully.");
    else toast.error("Workflow finished with errors.");
    return run;
  }, []);

  const listRuns = useCallback(
    (workflowId?: string) => nodeApi.listRuns(workflowId),
    [],
  );

  const value = useMemo<NodeContextValue>(
    () => ({
      status,
      metrics,
      analytics,
      connections,
      config,
      logs,
      link,
      lastError,
      services,
      workflows,
      refresh,
      kick,
      saveConfig,
      restart,
      adminKey,
      setAdminKey,
      desktop: isDesktop,
      nodeProc,
      startNode,
      stopNode,
      reloadServices,
      reloadWorkflows,
      saveService,
      deleteService,
      saveWorkflow,
      deleteWorkflow,
      runWorkflow,
      listRuns,
    }),
    [
      status,
      metrics,
      analytics,
      connections,
      config,
      logs,
      link,
      lastError,
      services,
      workflows,
      refresh,
      kick,
      saveConfig,
      restart,
      adminKey,
      setAdminKey,
      nodeProc,
      startNode,
      stopNode,
      reloadServices,
      reloadWorkflows,
      saveService,
      deleteService,
      saveWorkflow,
      deleteWorkflow,
      runWorkflow,
      listRuns,
    ],
  );

  return <NodeContext.Provider value={value}>{children}</NodeContext.Provider>;
}

export function useNode() {
  const ctx = useContext(NodeContext);
  if (!ctx) throw new Error("useNode must be used within a NodeProvider");
  return ctx;
}
