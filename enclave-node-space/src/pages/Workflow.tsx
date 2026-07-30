import { motion } from "framer-motion";
import {
  Boxes,
  CheckCircle2,
  ChevronRight,
  GitBranch,
  Play,
  Plus,
  Save,
  Trash2,
  XCircle,
  Zap,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { ServicesManager } from "@/components/enclave/services-manager";
import { WorkflowCanvas } from "@/components/enclave/workflow-canvas";
import { useNode } from "@/hooks/use-node";
import { Run, Workflow as WF, WorkflowNode } from "@/lib/node-api";
import { cn } from "@/lib/utils";

const selectCls =
  "flex h-10 w-full rounded-md border border-input bg-background/60 px-3 text-sm ring-offset-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

function newWorkflowTemplate(): Partial<WF> {
  return {
    name: "New workflow",
    description: "",
    enabled: false,
    trigger: { type: "manual", event: "", intervalSeconds: 60, webhookPath: "" },
    nodes: [
      {
        id: "trigger",
        type: "trigger",
        title: "Trigger",
        serviceId: "",
        method: "",
        path: "",
        body: "",
        headers: null,
        position: { x: 40, y: 60 },
      },
    ],
    connections: [],
  };
}

export default function Workflow() {
  const {
    workflows,
    services,
    saveWorkflow,
    deleteWorkflow,
    runWorkflow,
    listRuns,
    link,
  } = useNode();

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [draft, setDraft] = useState<WF | null>(null);
  const [servicesOpen, setServicesOpen] = useState(false);
  const [runs, setRuns] = useState<Run[]>([]);
  const [editingNode, setEditingNode] = useState<WorkflowNode | null>(null);
  const [isNewNode, setIsNewNode] = useState(false);
  const [running, setRunning] = useState(false);

  const selected = workflows.find((w) => w.id === selectedId) ?? null;
  const dirty = draft && selected ? JSON.stringify(draft) !== JSON.stringify(selected) : !!draft;

  // Select the first workflow once loaded.
  useEffect(() => {
    if (!selectedId && workflows.length > 0) setSelectedId(workflows[0].id);
  }, [workflows, selectedId]);

  // Sync the editable draft when selection changes.
  useEffect(() => {
    if (selected) setDraft(structuredClone(selected));
    else setDraft(null);
  }, [selectedId]); // eslint-disable-line react-hooks/exhaustive-deps

  const loadRuns = useCallback(
    async (id: string) => {
      try {
        setRuns(await listRuns(id));
      } catch {
        setRuns([]);
      }
    },
    [listRuns],
  );

  useEffect(() => {
    if (selectedId) void loadRuns(selectedId);
  }, [selectedId, loadRuns]);

  async function createWorkflow() {
    try {
      const created = await saveWorkflow(newWorkflowTemplate());
      setSelectedId(created.id);
      toast.success("Workflow created.");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Create failed");
    }
  }

  async function save() {
    if (!draft) return;
    try {
      await saveWorkflow(draft);
      toast.success("Workflow saved.");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Save failed");
    }
  }

  async function run() {
    if (!draft) return;
    if (dirty) {
      await save();
    }
    setRunning(true);
    try {
      await runWorkflow(draft.id);
      await loadRuns(draft.id);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Run failed");
    } finally {
      setRunning(false);
    }
  }

  async function removeWorkflow() {
    if (!draft) return;
    try {
      await deleteWorkflow(draft.id);
      setSelectedId(null);
      toast.success("Workflow deleted.");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Delete failed");
    }
  }

  function patch(p: Partial<WF>) {
    setDraft((d) => (d ? { ...d, ...p } : d));
  }
  function patchTrigger(p: Partial<WF["trigger"]>) {
    setDraft((d) => (d ? { ...d, trigger: { ...d.trigger, ...p } } : d));
  }

  function moveNode(id: string, x: number, y: number) {
    setDraft((d) =>
      d
        ? {
            ...d,
            nodes: d.nodes.map((n) =>
              n.id === id ? { ...n, position: { x, y } } : n,
            ),
          }
        : d,
    );
  }

  function deleteNode(id: string) {
    setDraft((d) =>
      d
        ? {
            ...d,
            nodes: d.nodes.filter((n) => n.id !== id),
            connections: d.connections.filter(
              (c) => c.from !== id && c.to !== id,
            ),
          }
        : d,
    );
  }

  function openNewNode() {
    if (services.length === 0) {
      toast.info("Add a service first - that's what action nodes call.");
      setServicesOpen(true);
      return;
    }
    setIsNewNode(true);
    setEditingNode({
      id: `node-${Date.now().toString(36)}`,
      type: "action",
      title: "New action",
      serviceId: services[0].id,
      method: "POST",
      path: "",
      body: "",
      headers: null,
      position: { x: 0, y: 0 },
    });
  }

  function commitNode(node: WorkflowNode) {
    setDraft((d) => {
      if (!d) return d;
      if (isNewNode) {
        // Place to the right of the current rightmost node and auto-connect.
        const rightmost = d.nodes.reduce((a, b) =>
          b.position.x > a.position.x ? b : a,
        );
        const placed = {
          ...node,
          position: { x: rightmost.position.x + 250, y: rightmost.position.y },
        };
        return {
          ...d,
          nodes: [...d.nodes, placed],
          connections: [...d.connections, { from: rightmost.id, to: placed.id }],
        };
      }
      return {
        ...d,
        nodes: d.nodes.map((n) => (n.id === node.id ? node : n)),
      };
    });
    setEditingNode(null);
    setIsNewNode(false);
  }

  const actionCount = useMemo(
    () => draft?.nodes.filter((n) => n.type === "action").length ?? 0,
    [draft],
  );

  return (
    <div className="space-y-6">
      {/* Header */}
      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardContent className="flex flex-wrap items-center justify-between gap-4 p-6">
          <div className="flex items-start gap-4">
            <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border border-primary/40 bg-primary/10 text-primary">
              <GitBranch className="h-5 w-5" />
            </div>
            <div>
              <h2 className="text-lg font-bold tracking-tight">
                Workflow orchestration
              </h2>
              <p className="mt-1 max-w-2xl text-sm text-muted-foreground">
                Connect external services to your node and build automations on
                top of the relay - triggered manually, on device events, on a
                schedule, or via inbound webhooks.
              </p>
            </div>
          </div>
          <Button variant="outline" onClick={() => setServicesOpen(true)} className="gap-2">
            <Boxes className="h-4 w-4" /> Services
            <Badge className="ml-1 h-5 min-w-5 justify-center px-1.5">
              {services.length}
            </Badge>
          </Button>
        </CardContent>
      </Card>

      {link !== "online" && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-200">
          Node offline - connect to manage workflows.
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[260px_1fr]">
        {/* Workflow list */}
        <Card className="border-border/60 bg-card/70 backdrop-blur">
          <CardContent className="space-y-2 p-3">
            <Button onClick={createWorkflow} className="w-full gap-2">
              <Plus className="h-4 w-4" /> New workflow
            </Button>
            <div className="space-y-1 pt-1">
              {workflows.length === 0 && (
                <p className="px-2 py-6 text-center text-xs text-muted-foreground">
                  No workflows yet.
                </p>
              )}
              {workflows.map((w) => (
                <button
                  key={w.id}
                  onClick={() => setSelectedId(w.id)}
                  className={cn(
                    "flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm transition-colors",
                    w.id === selectedId
                      ? "bg-primary/10 text-foreground"
                      : "text-muted-foreground hover:bg-muted/40 hover:text-foreground",
                  )}
                >
                  <span
                    className={cn(
                      "h-2 w-2 shrink-0 rounded-full",
                      w.enabled ? "bg-emerald-500" : "bg-muted-foreground/50",
                    )}
                  />
                  <span className="min-w-0 flex-1 truncate">{w.name}</span>
                  <ChevronRight className="h-3.5 w-3.5 shrink-0 opacity-50" />
                </button>
              ))}
            </div>
          </CardContent>
        </Card>

        {/* Editor */}
        {draft ? (
          <div className="min-w-0 space-y-4">
            <Card className="border-border/60 bg-card/70 backdrop-blur">
              <CardContent className="space-y-4 p-5">
                <div className="flex flex-wrap items-center gap-3">
                  <Input
                    value={draft.name}
                    onChange={(e) => patch({ name: e.target.value })}
                    className="h-9 max-w-xs text-base font-semibold"
                  />
                  <label className="flex items-center gap-2 text-sm text-muted-foreground">
                    <Switch
                      checked={draft.enabled}
                      onCheckedChange={(v) => patch({ enabled: v })}
                    />
                    {draft.enabled ? "Enabled" : "Disabled"}
                  </label>
                  <div className="ml-auto flex items-center gap-2">
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={removeWorkflow}
                      className="text-destructive hover:text-destructive"
                    >
                      <Trash2 className="h-4 w-4" />
                    </Button>
                    <Button variant="outline" onClick={save} disabled={!dirty} className="gap-2">
                      <Save className="h-4 w-4" /> Save
                    </Button>
                    <Button onClick={run} disabled={running} className="gap-2">
                      <Play className="h-4 w-4" /> {running ? "Running..." : "Run"}
                    </Button>
                  </div>
                </div>

                {/* Trigger config */}
                <div className="grid gap-3 rounded-xl border border-border/50 bg-muted/20 p-3 sm:grid-cols-2 lg:grid-cols-4">
                  <div className="space-y-1.5">
                    <Label className="text-xs">Trigger</Label>
                    <select
                      className={selectCls}
                      value={draft.trigger.type}
                      onChange={(e) => patchTrigger({ type: e.target.value as WF["trigger"]["type"] })}
                    >
                      <option value="manual">Manual</option>
                      <option value="event">Device event</option>
                      <option value="schedule">Schedule</option>
                      <option value="webhook">Webhook</option>
                    </select>
                  </div>
                  {draft.trigger.type === "event" && (
                    <div className="space-y-1.5">
                      <Label className="text-xs">Event</Label>
                      <select
                        className={selectCls}
                        value={draft.trigger.event}
                        onChange={(e) => patchTrigger({ event: e.target.value })}
                      >
                        <option value="">Any</option>
                        <option value="device.connected">device.connected</option>
                        <option value="device.disconnected">device.disconnected</option>
                      </select>
                    </div>
                  )}
                  {draft.trigger.type === "schedule" && (
                    <div className="space-y-1.5">
                      <Label className="text-xs">Every (seconds)</Label>
                      <Input
                        type="number"
                        value={draft.trigger.intervalSeconds}
                        onChange={(e) => patchTrigger({ intervalSeconds: Number(e.target.value) })}
                      />
                    </div>
                  )}
                  {draft.trigger.type === "webhook" && (
                    <div className="space-y-1.5 sm:col-span-2">
                      <Label className="text-xs">Webhook path</Label>
                      <Input
                        value={draft.trigger.webhookPath}
                        onChange={(e) => patchTrigger({ webhookPath: e.target.value })}
                        placeholder="deploy-hook"
                        className="font-mono"
                      />
                    </div>
                  )}
                  <div className="flex items-end text-xs text-muted-foreground">
                    {actionCount} action{actionCount === 1 ? "" : "s"}
                  </div>
                </div>

                {/* Canvas */}
                <WorkflowCanvas
                  workflow={draft}
                  services={services}
                  onMoveNode={moveNode}
                  onEditNode={(n) => {
                    setIsNewNode(false);
                    setEditingNode(n);
                  }}
                  onDeleteNode={deleteNode}
                />
                <div className="flex items-center justify-between">
                  <p className="text-xs text-muted-foreground">
                    Drag nodes to arrange. New actions auto-connect to the chain.
                  </p>
                  <Button variant="outline" size="sm" onClick={openNewNode} className="gap-2">
                    <Plus className="h-4 w-4" /> Add action
                  </Button>
                </div>
              </CardContent>
            </Card>

            {/* Run history */}
            <Card className="border-border/60 bg-card/70 backdrop-blur">
              <CardContent className="p-5">
                <div className="mb-3 flex items-center gap-2">
                  <Zap className="h-4 w-4 text-primary" />
                  <h3 className="text-sm font-semibold">Recent runs</h3>
                </div>
                {runs.length === 0 ? (
                  <p className="py-6 text-center text-xs text-muted-foreground">
                    No runs yet. Hit Run to execute this workflow.
                  </p>
                ) : (
                  <div className="space-y-2">
                    {runs.map((r) => (
                      <details
                        key={r.id}
                        className="rounded-lg border border-border/50 bg-muted/20 p-3 text-sm"
                      >
                        <summary className="flex cursor-pointer items-center gap-2">
                          {r.status === "ok" ? (
                            <CheckCircle2 className="h-4 w-4 text-emerald-500" />
                          ) : (
                            <XCircle className="h-4 w-4 text-destructive" />
                          )}
                          <span className="font-mono text-xs">{r.trigger}</span>
                          <span className="text-muted-foreground">
                            {r.steps.length} step{r.steps.length === 1 ? "" : "s"}
                          </span>
                          <span className="ml-auto text-xs text-muted-foreground">
                            {new Date(r.startedAt).toLocaleTimeString()}
                          </span>
                        </summary>
                        <div className="mt-2 space-y-1.5 border-t border-border/40 pt-2">
                          {r.steps.map((s, i) => (
                            <div key={i} className="font-mono text-[11px]">
                              <span
                                className={
                                  s.status === "ok"
                                    ? "text-emerald-400"
                                    : "text-destructive"
                                }
                              >
                                [{s.httpStatus || s.status}]
                              </span>{" "}
                              <span className="text-foreground/80">{s.request}</span>
                              {s.error && (
                                <span className="text-destructive"> - {s.error}</span>
                              )}
                            </div>
                          ))}
                        </div>
                      </details>
                    ))}
                  </div>
                )}
              </CardContent>
            </Card>
          </div>
        ) : (
          <Card className="border-border/60 bg-card/70 backdrop-blur">
            <CardContent className="flex h-72 flex-col items-center justify-center gap-3 text-center">
              <GitBranch className="h-8 w-8 text-muted-foreground" />
              <p className="text-sm text-muted-foreground">
                Select a workflow or create a new one to start building.
              </p>
              <Button onClick={createWorkflow} className="gap-2">
                <Plus className="h-4 w-4" /> New workflow
              </Button>
            </CardContent>
          </Card>
        )}
      </div>

      <ServicesManager open={servicesOpen} onOpenChange={setServicesOpen} />

      {/* Node editor */}
      <Dialog
        open={!!editingNode}
        onOpenChange={(o) => {
          if (!o) {
            setEditingNode(null);
            setIsNewNode(false);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{isNewNode ? "Add action" : "Edit action"}</DialogTitle>
          </DialogHeader>
          {editingNode && (
            <div className="space-y-4">
              <div className="space-y-1.5">
                <Label>Title</Label>
                <Input
                  value={editingNode.title}
                  onChange={(e) =>
                    setEditingNode({ ...editingNode, title: e.target.value })
                  }
                />
              </div>
              <div className="grid grid-cols-[110px_1fr] gap-3">
                <div className="space-y-1.5">
                  <Label>Method</Label>
                  <select
                    className={selectCls}
                    value={editingNode.method || "POST"}
                    onChange={(e) =>
                      setEditingNode({ ...editingNode, method: e.target.value })
                    }
                  >
                    {["GET", "POST", "PUT", "PATCH", "DELETE"].map((m) => (
                      <option key={m} value={m}>
                        {m}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="space-y-1.5">
                  <Label>Service</Label>
                  <select
                    className={selectCls}
                    value={editingNode.serviceId}
                    onChange={(e) =>
                      setEditingNode({ ...editingNode, serviceId: e.target.value })
                    }
                  >
                    {services.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div className="space-y-1.5">
                <Label>Path</Label>
                <Input
                  value={editingNode.path}
                  onChange={(e) =>
                    setEditingNode({ ...editingNode, path: e.target.value })
                  }
                  placeholder="/messages"
                  className="font-mono"
                />
              </div>
              <div className="space-y-1.5">
                <Label>Body (supports {"{{trigger.data.x}}"} templating)</Label>
                <Textarea
                  value={editingNode.body}
                  onChange={(e) =>
                    setEditingNode({ ...editingNode, body: e.target.value })
                  }
                  placeholder='{ "text": "Device {{trigger.data.deviceId}} connected" }'
                  className="font-mono text-xs"
                />
              </div>
              <div className="flex justify-end gap-2">
                <Button
                  variant="outline"
                  onClick={() => {
                    setEditingNode(null);
                    setIsNewNode(false);
                  }}
                >
                  Cancel
                </Button>
                <Button onClick={() => commitNode(editingNode)}>
                  {isNewNode ? "Add node" : "Save node"}
                </Button>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
