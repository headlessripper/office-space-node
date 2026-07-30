import { useEffect, useMemo, useRef, useState } from "react";
import { Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { useNode } from "@/hooks/use-node";
import { cn } from "@/lib/utils";

const levelColor: Record<string, string> = {
  info: "text-sky-400",
  warn: "text-amber-400",
  error: "text-red-400",
};

export default function Logs() {
  const { logs } = useNode();
  const [filter, setFilter] = useState<"all" | "info" | "warn" | "error">(
    "all",
  );
  const scrollRef = useRef<HTMLDivElement>(null);

  const filtered = useMemo(
    () => (filter === "all" ? logs : logs.filter((l) => l.level === filter)),
    [logs, filter],
  );

  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [filtered.length]);

  function exportLogs() {
    const body = logs
      .map(
        (l) =>
          `${new Date(l.ts).toISOString()} [${l.level.toUpperCase()}] ${l.msg}`,
      )
      .join("\n");
    const blob = new Blob([body], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `enclave-node-log-${Date.now()}.txt`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <Card className="flex h-[calc(100vh-11rem)] flex-col border-border/60 bg-card/70 backdrop-blur">
      <CardHeader className="flex-row items-center justify-between space-y-0 border-b border-border/60">
        <CardTitle className="text-base font-semibold">Live logs</CardTitle>
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1 rounded-lg border border-border/60 bg-muted/30 p-1">
            {(["all", "info", "warn", "error"] as const).map((f) => (
              <button
                key={f}
                onClick={() => setFilter(f)}
                className={cn(
                  "rounded-md px-2.5 py-1 text-xs font-medium capitalize transition-colors",
                  filter === f
                    ? "bg-background text-foreground shadow-sm"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {f}
              </button>
            ))}
          </div>
          <Button
            variant="outline"
            size="sm"
            onClick={exportLogs}
            className="gap-1.5"
          >
            <Download className="h-3.5 w-3.5" /> Export
          </Button>
        </div>
      </CardHeader>
      <CardContent className="min-h-0 flex-1 p-0">
        <div
          ref={scrollRef}
          className="h-full overflow-auto p-4 font-mono text-xs leading-relaxed"
        >
          {filtered.length === 0 ? (
            <div className="flex h-full items-center justify-center text-muted-foreground">
              No log entries.
            </div>
          ) : (
            filtered.map((l) => (
              <div
                key={l.id}
                className="flex items-start gap-3 border-b border-border/30 py-1.5"
              >
                <span className="shrink-0 text-muted-foreground/70">
                  {new Date(l.ts).toLocaleTimeString()}
                </span>
                <Badge
                  variant="outline"
                  className={cn(
                    "shrink-0 border-border/60 px-1.5 py-0 text-[10px] uppercase",
                    levelColor[l.level],
                  )}
                >
                  {l.level}
                </Badge>
                <span className="text-foreground/90">{l.msg}</span>
              </div>
            ))
          )}
        </div>
      </CardContent>
    </Card>
  );
}
