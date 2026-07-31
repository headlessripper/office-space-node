import { AnimatePresence, motion } from "framer-motion";
import {
  Apple,
  Monitor,
  Smartphone,
  Terminal,
  UserX,
  Wifi,
} from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useNode } from "@/hooks/use-node";
import { ConnectionInfo } from "@/lib/node-api";
import { cn } from "@/lib/utils";

// DialogFooter is not in the ui/dialog export set, so declare a tiny local one.
function LocalFooter({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
      {children}
    </div>
  );
}

function platformIcon(platform: string) {
  const p = platform.toLowerCase();
  if (p.includes("mac") || p.includes("ios")) return Apple;
  if (p.includes("win")) return Monitor;
  if (p.includes("linux")) return Terminal;
  if (p.includes("android") || p.includes("phone")) return Smartphone;
  return Wifi;
}

function since(iso: string) {
  const diff = Date.now() - new Date(iso).getTime();
  const m = Math.floor(diff / 60000);
  if (m < 1) return "just now";
  if (m < 60) return `${m}m ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ago`;
  return `${Math.floor(h / 24)}d ago`;
}

export default function Connections() {
  const { connections, kick, link } = useNode();
  const [target, setTarget] = useState<ConnectionInfo | null>(null);
  const [busy, setBusy] = useState(false);

  async function confirmKick() {
    if (!target) return;
    setBusy(true);
    try {
      await kick(target.device_id);
      setTarget(null);
    } catch {
      /* toast already shown */
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardHeader className="flex-row items-start justify-between gap-4 space-y-0">
          <div className="min-w-0">
            <CardTitle className="text-base font-semibold">
              Connected devices
            </CardTitle>
            <p className="mt-1 text-sm text-muted-foreground">
              Live WebSocket sessions on this relay.{" "}
              {link !== "online" && (
                <span className="text-amber-400">Node offline. Showing last known state.</span>
              )}
            </p>
          </div>
          <Badge
            variant="outline"
            className="shrink-0 whitespace-nowrap border-primary/40 bg-primary/10 text-primary"
          >
            {connections.length} online
          </Badge>
        </CardHeader>
        <CardContent className="p-0">
          <div className="grid grid-cols-[1fr] divide-y divide-border/60">
            <div className="hidden grid-cols-12 gap-4 px-6 py-3 text-xs font-medium uppercase tracking-[0.16em] text-muted-foreground md:grid">
              <div className="col-span-5">Device</div>
              <div className="col-span-3">Platform</div>
              <div className="col-span-2">Connected</div>
              <div className="col-span-2 text-right">Action</div>
            </div>
            <AnimatePresence initial={false}>
              {connections.map((c) => {
                const Icon = platformIcon(c.platform);
                return (
                  <motion.div
                    key={c.device_id}
                    layout
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: "auto" }}
                    exit={{ opacity: 0, x: -24, height: 0 }}
                    transition={{ duration: 0.25 }}
                    className="grid grid-cols-2 items-center gap-4 px-6 py-4 md:grid-cols-12"
                  >
                    <div className="col-span-2 flex items-center gap-3 md:col-span-5">
                      <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-border bg-muted/40 text-primary">
                        <Icon className="h-5 w-5" />
                      </div>
                      <div className="min-w-0">
                        <div className="truncate font-medium">{c.name}</div>
                        <div className="truncate font-mono text-xs text-muted-foreground">
                          {c.device_id}
                        </div>
                      </div>
                    </div>
                    <div className="col-span-1 md:col-span-3">
                      <Badge
                        variant="outline"
                        className="border-border/60 capitalize"
                      >
                        {c.platform}
                      </Badge>
                    </div>
                    <div className="hidden text-sm text-muted-foreground md:col-span-2 md:block">
                      {since(c.connected_at)}
                    </div>
                    <div className="col-span-1 flex justify-end md:col-span-2">
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setTarget(c)}
                        className="gap-1.5 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
                      >
                        <UserX className="h-3.5 w-3.5" />
                        Kick
                      </Button>
                    </div>
                  </motion.div>
                );
              })}
            </AnimatePresence>
            {connections.length === 0 && (
              <div className="px-6 py-16 text-center text-sm text-muted-foreground">
                No devices connected.
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      <Dialog open={!!target} onOpenChange={(o) => !o && setTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Kick device?</DialogTitle>
            <DialogDescription>
              This immediately closes the WebSocket session for{" "}
              <span className="font-medium text-foreground">
                {target?.name}
              </span>
              {" "}
              (<span className="font-mono">{target?.device_id}</span>). The
              device may reconnect unless blocked upstream.
            </DialogDescription>
          </DialogHeader>
          <LocalFooter>
            <Button variant="outline" onClick={() => setTarget(null)}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              onClick={confirmKick}
              disabled={busy}
              className={cn(busy && "opacity-70")}
            >
              {busy ? "Kicking..." : "Kick device"}
            </Button>
          </LocalFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
