import { motion } from "framer-motion";
import {
  ArrowRight,
  BarChart3,
  Boxes,
  CheckCircle2,
  Database,
  Gauge,
  HardDrive,
  MessageSquare,
} from "lucide-react";
import { useMemo } from "react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { AnimatedNumber, StatCard } from "@/components/enclave/stat-card";
import { useNode } from "@/hooks/use-node";
import { formatBytes, MetricSample } from "@/lib/node-api";

// Derive a per-second throughput series from the cumulative byte counters in the
// metrics history.
function throughputSeries(samples: MetricSample[]): number[] {
  const out: number[] = [];
  for (let i = 1; i < samples.length; i++) {
    const dt = (samples[i].ts - samples[i - 1].ts) / 1000;
    const db = samples[i].bytes - samples[i - 1].bytes;
    out.push(dt > 0 ? Math.max(0, db / dt) : 0);
  }
  return out;
}

function ThroughputChart({ data }: { data: number[] }) {
  const pts = data.slice(-60);
  const w = 100;
  const h = 44;
  const max = Math.max(1, ...pts);
  if (pts.length < 2) {
    return (
      <div className="flex h-20 items-center justify-center text-xs text-muted-foreground">
        Waiting for transfer activity...
      </div>
    );
  }
  const path = pts
    .map((v, i) => `${(i / (pts.length - 1)) * w},${h - (v / max) * h}`)
    .join(" ");
  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="h-20 w-full" preserveAspectRatio="none">
      <defs>
        <linearGradient id="tp" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="hsl(var(--primary))" stopOpacity="0.5" />
          <stop offset="100%" stopColor="hsl(var(--primary))" stopOpacity="0" />
        </linearGradient>
      </defs>
      <polyline points={`0,${h} ${path} ${w},${h}`} fill="url(#tp)" />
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

function since(ts: number) {
  const diff = Date.now() - ts;
  const m = Math.floor(diff / 60000);
  if (m < 1) return "just now";
  if (m < 60) return `${m}m ago`;
  const hrs = Math.floor(m / 60);
  if (hrs < 24) return `${hrs}h ago`;
  return `${Math.floor(hrs / 24)}d ago`;
}

const statusStyles: Record<string, string> = {
  complete: "border-emerald-500/40 bg-emerald-500/10 text-emerald-400",
  active: "border-primary/40 bg-primary/10 text-primary",
  requested: "border-border/60 text-muted-foreground",
};

export default function Analytics() {
  const { analytics, metrics, connections, link } = useNode();
  const online = link === "online";

  const tput = useMemo(() => throughputSeries(metrics), [metrics]);
  const nameOf = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of connections) map.set(c.device_id, c.name);
    return (id: string) => map.get(id) || id;
  }, [connections]);

  const currentTput = tput.length ? tput[tput.length - 1] : 0;
  const byType = analytics?.messagesByType ?? {};
  const typeEntries = Object.entries(byType).sort((a, b) => b[1] - a[1]);
  const maxType = Math.max(1, ...typeEntries.map(([, v]) => v));

  return (
    <div className="space-y-6">
      {!online && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-200">
          Node offline. Analytics show the last known totals; connect to see live
          traffic.
        </div>
      )}

      {/* Stat grid */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          index={0}
          label="Total data sent"
          icon={HardDrive}
          accent
          value={formatBytes(analytics?.totalBytes ?? 0)}
          hint={`${analytics?.totalFrames?.toLocaleString() ?? 0} binary frames`}
        />
        <StatCard
          index={1}
          label="Transfers"
          icon={Boxes}
          value={<AnimatedNumber value={analytics?.totalTransfers ?? 0} />}
          hint={`${analytics?.completedTransfers ?? 0} completed, ${analytics?.activeTransfers ?? 0} active`}
        />
        <StatCard
          index={2}
          label="Messages routed"
          icon={MessageSquare}
          value={<AnimatedNumber value={analytics?.totalMessages ?? 0} />}
          hint="Chat, clipboard, receipts, calls"
        />
        <StatCard
          index={3}
          label="Live throughput"
          icon={Gauge}
          value={`${formatBytes(currentTput)}/s`}
          hint="Across all transfers"
        />
      </div>

      {/* Throughput + message mix */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card className="border-border/60 bg-card/70 backdrop-blur lg:col-span-2">
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle className="text-base font-semibold">
              Transfer throughput
            </CardTitle>
            <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <BarChart3 className="h-3.5 w-3.5 text-primary" />
              bytes / second
            </div>
          </CardHeader>
          <CardContent>
            <ThroughputChart data={tput} />
            <p className="mt-2 text-xs text-muted-foreground">
              Data moved through the relay per second, derived from live metrics.
            </p>
          </CardContent>
        </Card>

        <Card className="border-border/60 bg-card/70 backdrop-blur">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <MessageSquare className="h-4 w-4 text-primary" /> Message mix
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-2.5">
            {typeEntries.length === 0 ? (
              <p className="py-6 text-center text-xs text-muted-foreground">
                No messages yet.
              </p>
            ) : (
              typeEntries.slice(0, 7).map(([type, count]) => (
                <div key={type} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium capitalize">
                      {type.replace(/_/g, " ")}
                    </span>
                    <span className="font-mono text-muted-foreground">
                      {count.toLocaleString()}
                    </span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted/40">
                    <div
                      className="h-full rounded-full bg-gradient-to-r from-primary/70 to-primary"
                      style={{ width: `${(count / maxType) * 100}%` }}
                    />
                  </div>
                </div>
              ))
            )}
          </CardContent>
        </Card>
      </div>

      {/* Top devices */}
      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base font-semibold">
            <Database className="h-4 w-4 text-primary" /> Top devices by data sent
          </CardTitle>
        </CardHeader>
        <CardContent>
          {(analytics?.topDevices?.length ?? 0) === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">
              No traffic recorded yet.
            </p>
          ) : (
            <div className="space-y-2">
              {analytics!.topDevices.map((d, i) => (
                <div
                  key={d.deviceId}
                  className="flex items-center gap-3 rounded-lg border border-border/50 bg-muted/20 p-3"
                >
                  <span className="w-5 text-center font-mono text-xs text-muted-foreground">
                    {i + 1}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium">
                      {nameOf(d.deviceId)}
                    </div>
                    <div className="truncate font-mono text-[11px] text-muted-foreground">
                      {d.deviceId}
                    </div>
                  </div>
                  <div className="text-right">
                    <div className="font-mono text-sm font-semibold">
                      {formatBytes(d.bytes)}
                    </div>
                    <div className="text-[11px] text-muted-foreground">
                      {d.transfers} transfers
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Recent transfers */}
      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
      >
        <Card className="border-border/60 bg-card/70 backdrop-blur">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base font-semibold">
              <CheckCircle2 className="h-4 w-4 text-primary" /> Recent transfers
            </CardTitle>
          </CardHeader>
          <CardContent className="p-0">
            <div className="hidden grid-cols-12 gap-4 px-6 py-3 text-xs font-medium uppercase tracking-[0.16em] text-muted-foreground md:grid">
              <div className="col-span-4">File</div>
              <div className="col-span-4">Route</div>
              <div className="col-span-2">Size</div>
              <div className="col-span-2 text-right">When</div>
            </div>
            <div className="divide-y divide-border/60">
              {(analytics?.recentTransfers?.length ?? 0) === 0 ? (
                <div className="px-6 py-14 text-center text-sm text-muted-foreground">
                  No transfers have flowed through this node yet.
                </div>
              ) : (
                analytics!.recentTransfers.map((t) => (
                  <div
                    key={t.id}
                    className="grid grid-cols-2 items-center gap-4 px-6 py-3 md:grid-cols-12"
                  >
                    <div className="col-span-2 flex min-w-0 items-center gap-2 md:col-span-4">
                      <Badge
                        variant="outline"
                        className={`shrink-0 px-1.5 text-[10px] uppercase ${statusStyles[t.status] ?? ""}`}
                      >
                        {t.status}
                      </Badge>
                      <span className="truncate text-sm">
                        {t.name || <span className="text-muted-foreground">unnamed</span>}
                      </span>
                    </div>
                    <div className="col-span-1 flex items-center gap-1.5 truncate font-mono text-xs text-muted-foreground md:col-span-4">
                      <span className="truncate">{nameOf(t.from)}</span>
                      <ArrowRight className="h-3 w-3 shrink-0" />
                      <span className="truncate">{nameOf(t.to)}</span>
                    </div>
                    <div className="col-span-1 font-mono text-sm md:col-span-2">
                      {formatBytes(t.bytes || t.declaredSize)}
                    </div>
                    <div className="hidden text-right text-xs text-muted-foreground md:col-span-2 md:block">
                      {since(t.updatedAt)}
                    </div>
                  </div>
                ))
              )}
            </div>
          </CardContent>
        </Card>
      </motion.div>
    </div>
  );
}
