import { motion } from "framer-motion";
import {
  Activity,
  AlertTriangle,
  Cpu,
  Globe,
  MemoryStick,
  Play,
  Power,
  RefreshCw,
  Server,
  Square,
  Users,
  Zap,
} from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { AnimatedNumber, StatCard } from "@/components/enclave/stat-card";
import { useNode } from "@/hooks/use-node";
import { formatUptime, MetricSample } from "@/lib/node-api";
import { cn } from "@/lib/utils";

function MetricChart({
  samples,
  field,
  max,
}: {
  samples: MetricSample[];
  field: "cpuPercent" | "devices";
  max: number;
}) {
  const w = 100;
  const h = 40;
  const data = samples.slice(-48);
  if (data.length < 2) {
    return (
      <div className="flex h-16 items-center justify-center text-xs text-muted-foreground">
        Collecting live data...
      </div>
    );
  }
  const path = data
    .map((s, i) => {
      const v = Math.min(s[field], max);
      return `${(i / (data.length - 1)) * w},${h - (v / max) * h}`;
    })
    .join(" ");
  return (
    <svg
      viewBox={`0 0 ${w} ${h}`}
      className="h-16 w-full"
      preserveAspectRatio="none"
    >
      <defs>
        <linearGradient id={`g-${field}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="hsl(var(--primary))" stopOpacity="0.5" />
          <stop offset="100%" stopColor="hsl(var(--primary))" stopOpacity="0" />
        </linearGradient>
      </defs>
      <polyline points={`0,${h} ${path} ${w},${h}`} fill={`url(#g-${field})`} />
      <polyline
        points={path}
        fill="none"
        stroke="hsl(var(--primary))"
        strokeWidth={1.5}
        strokeLinejoin="round"
        strokeLinecap="round"
      />
    </svg>
  );
}

export default function Overview() {
  const {
    status,
    metrics,
    connections,
    link,
    refresh,
    restart,
    lastError,
    desktop,
    nodeProc,
    startNode,
    stopNode,
  } = useNode();
  const online = link === "online";
  const running = nodeProc?.running;
  const [confirmRestart, setConfirmRestart] = useState(false);
  const latest = metrics[metrics.length - 1];
  const memPct =
    latest && latest.memTotalMB
      ? Math.round((latest.memMB / latest.memTotalMB) * 100)
      : 0;

  return (
    <div className="space-y-6">
      {!online && (
        <motion.div
          initial={{ opacity: 0, y: -8 }}
          animate={{ opacity: 1, y: 0 }}
          className="flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 p-4"
        >
          <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-amber-500" />
          <div className="text-sm">
            <p className="font-medium text-amber-200">
              {desktop && nodeProc && !nodeProc.running
                ? nodeProc.error
                  ? "The Office Space Node process stopped unexpectedly."
                  : "The Office Space Node is stopped."
                : link === "connecting"
                  ? "Connecting to your Office Space Node..."
                  : "Can't reach the node's management API."}
            </p>
            <p className="mt-0.5 text-amber-200/70">
              {desktop && nodeProc?.error
                ? `${nodeProc.error}${nodeProc.exitCode != null ? ` (exit code ${nodeProc.exitCode})` : ""}. `
                : lastError
                  ? `Last error: ${lastError}. `
                  : ""}
              {desktop && nodeProc && !nodeProc.running
                ? "Open the Logs tab for the reason, then press Start node."
                : `Ensure the node is running and its management port (${status?.mgmtPort ?? 47826}) is reachable.`}
            </p>
          </div>
        </motion.div>
      )}

      {/* Status panel */}
      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
      >
        <Card className="relative overflow-hidden border-border/60 bg-card/70 backdrop-blur">
          <div className="enclave-grid pointer-events-none absolute inset-0 opacity-40" />
          <CardContent className="relative flex flex-col gap-6 p-6 md:flex-row md:items-center md:justify-between">
            <div className="flex items-center gap-5">
              <div
                className={cn(
                  "relative flex h-20 w-20 shrink-0 items-center justify-center rounded-2xl border",
                  online
                    ? "border-primary/50 bg-primary/15 text-primary shadow-[0_0_40px_-8px_hsl(var(--primary))]"
                    : "border-border bg-muted/40 text-muted-foreground",
                )}
              >
                {online && (
                  <span className="absolute inset-0 animate-ping rounded-2xl border border-primary/40" />
                )}
                <Power className="h-8 w-8" />
              </div>
              <div>
                <div className="flex items-center gap-2">
                  <span
                    className={cn(
                      "inline-block h-2.5 w-2.5 rounded-full",
                      online
                        ? "bg-emerald-500"
                        : link === "connecting"
                          ? "bg-amber-500"
                          : "bg-red-500",
                    )}
                  />
                  <h2 className="text-xl font-bold tracking-tight">
                    {online
                      ? "Relay Online"
                      : link === "connecting"
                        ? "Connecting..."
                        : "Node Offline"}
                  </h2>
                </div>
                <p className="mt-1 max-w-md text-sm text-muted-foreground">
                  {online
                    ? `Connected to ${status?.orgName ?? "your node"} on the ${status?.plan ?? ""} plan (${status?.licenseMode ?? ""} mode).`
                    : "Waiting for the Office Space Node management API to respond."}
                </p>
                <div className="mt-3 flex flex-wrap items-center gap-2">
                  <Badge variant="outline" className="border-border/60 uppercase tracking-[0.18em]">
                    {status?.mode ?? "n/a"} mode
                  </Badge>
                  <Badge variant="outline" className="border-border/60 font-mono lowercase tracking-normal">
                    v{status?.version ?? "n/a"}
                  </Badge>
                  <Badge variant="outline" className="border-border/60 font-mono lowercase tracking-normal">
                    {status?.nodeId ?? "n/a"}
                  </Badge>
                </div>
              </div>
            </div>
            <div className="flex items-center gap-3">
              <Button variant="outline" onClick={refresh} className="gap-2">
                <RefreshCw className="h-4 w-4" />
                Refresh
              </Button>
              {desktop && !running ? (
                <Button onClick={startNode} className="gap-2">
                  <Play className="h-4 w-4" />
                  Start node
                </Button>
              ) : (
                <>
                  {desktop && (
                    <Button variant="outline" onClick={stopNode} className="gap-2">
                      <Square className="h-4 w-4" />
                      Stop
                    </Button>
                  )}
                  <Button
                    onClick={() => setConfirmRestart(true)}
                    disabled={desktop ? !running : !online}
                    className="gap-2"
                  >
                    <Power className="h-4 w-4" />
                    Restart node
                  </Button>
                </>
              )}
            </div>
          </CardContent>
        </Card>
      </motion.div>

      {/* Stat grid */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          index={0}
          label="Connected devices"
          icon={Users}
          accent
          value={<AnimatedNumber value={status?.connectedDevices ?? connections.length} />}
          hint="Active WebSocket sessions"
        />
        <StatCard
          index={1}
          label="CPU"
          icon={Cpu}
          value={
            latest ? (
              <span>
                <AnimatedNumber value={latest.cpuPercent} format={(n) => n.toFixed(0)} />
                <span className="text-lg text-muted-foreground">%</span>
              </span>
            ) : (
              "-"
            )
          }
          hint="System-wide usage"
        />
        <StatCard
          index={2}
          label="Memory"
          icon={MemoryStick}
          value={
            latest ? (
              <span>
                <AnimatedNumber value={memPct} format={(n) => n.toFixed(0)} />
                <span className="text-lg text-muted-foreground">%</span>
              </span>
            ) : (
              "-"
            )
          }
          hint={latest ? `${latest.memMB} / ${latest.memTotalMB} MB` : "-"}
        />
        <StatCard
          index={3}
          label="Uptime"
          icon={Activity}
          value={status ? formatUptime(status.uptimeSeconds) : "-"}
          hint="Since last restart"
        />
      </div>

      {/* Charts + identity */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card className="border-border/60 bg-card/70 backdrop-blur lg:col-span-2">
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle className="text-base font-semibold">CPU load</CardTitle>
            <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <Zap className="h-3.5 w-3.5 text-primary" />
              sampled every 2s
            </div>
          </CardHeader>
          <CardContent>
            <MetricChart samples={metrics} field="cpuPercent" max={100} />
            <div className="mt-4 grid grid-cols-2 gap-4">
              <div>
                <div className="text-xs uppercase tracking-[0.16em] text-muted-foreground">
                  Devices over time
                </div>
                <MetricChart
                  samples={metrics}
                  field="devices"
                  max={Math.max(4, ...metrics.map((m) => m.devices))}
                />
              </div>
              <div className="flex flex-col justify-center gap-2 text-sm">
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Goroutines</span>
                  <span className="font-mono">{latest?.goroutines ?? "n/a"}</span>
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Relay port</span>
                  <span className="font-mono">{status?.port ?? "n/a"}</span>
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-muted-foreground">Mgmt port</span>
                  <span className="font-mono">{status?.mgmtPort ?? "n/a"}</span>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>

        <Card className="border-border/60 bg-card/70 backdrop-blur">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <Server className="h-4 w-4 text-primary" /> Node identity
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3 text-sm">
            {[
              ["Organisation", status?.orgName],
              ["Plan", status?.plan],
              ["License", status?.licenseMode],
              ["Node ID", status?.nodeId],
              ["Host", status?.host],
            ].map(([k, v]) => (
              <div key={k} className="flex items-center justify-between gap-4">
                <span className="text-muted-foreground">{k}</span>
                <span className="truncate font-mono text-foreground/90" title={String(v ?? "")}>
                  {v ?? "n/a"}
                </span>
              </div>
            ))}
            <div className="flex items-center gap-2 pt-1 text-xs text-muted-foreground">
              <Globe className="h-3.5 w-3.5" />
              {status ? `${status.host}:${status.port}` : "-"}
            </div>
          </CardContent>
        </Card>
      </div>

      <Dialog open={confirmRestart} onOpenChange={setConfirmRestart}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Restart the node?</DialogTitle>
            <DialogDescription>
              This re-executes the Office Space Node process, applying any saved
              configuration changes. Active device connections will briefly drop
              and reconnect.
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button variant="outline" onClick={() => setConfirmRestart(false)}>
              Cancel
            </Button>
            <Button
              onClick={async () => {
                setConfirmRestart(false);
                await restart();
              }}
            >
              Restart now
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
