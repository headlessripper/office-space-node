import {
  Activity,
  KeyRound,
  RefreshCw,
  Radio,
  Rocket,
  Satellite,
} from "lucide-react";
import RadialOrbitalTimeline, {
  TimelineItem,
} from "@/components/ui/radial-orbital-timeline";
import { Card, CardContent } from "@/components/ui/card";
import { useNode } from "@/hooks/use-node";

export default function Timeline() {
  const { status, link } = useNode();
  const online = link === "online";

  // Node lifecycle stages, with live status reflecting the running node: once
  // it's online, boot/license/relay are complete and the periodic tasks are
  // active; offline, everything is pending.
  const st = (
    completeWhenOnline: boolean,
    activeWhenOnline: boolean,
  ): TimelineItem["status"] => {
    if (!online) return "pending";
    if (completeWhenOnline) return "completed";
    if (activeWhenOnline) return "in-progress";
    return "pending";
  };

  const lifecycle: TimelineItem[] = [
    {
      id: 1,
      title: "Register",
      date: online ? "Done" : "Startup",
      content:
        "On launch the node registers with Zashiron over HTTPS and obtains its identity.",
      category: "Boot",
      icon: Rocket,
      relatedIds: [2],
      status: st(true, false),
      energy: online ? 100 : 10,
    },
    {
      id: 2,
      title: "License",
      date: status?.plan ? `${status.plan} plan` : "Startup",
      content:
        "Validates the org key / plan or a signed .zlic in air-gapped mode.",
      category: "Auth",
      icon: KeyRound,
      relatedIds: [1, 3],
      status: st(true, false),
      energy: online ? 95 : 10,
    },
    {
      id: 3,
      title: "Relay",
      date: online ? `${status?.connectedDevices ?? 0} devices` : "Idle",
      content:
        "Opens the WebSocket hub. Devices connect and route transfers, chat, and clipboard sync.",
      category: "Core",
      icon: Radio,
      relatedIds: [2, 4],
      status: st(true, false),
      energy: online ? 88 : 12,
    },
    {
      id: 4,
      title: "Heartbeat",
      date: "Every 6h",
      content:
        "Periodic license heartbeat keeps the plan validated. Fails safe if the plan lapses.",
      category: "Health",
      icon: Activity,
      relatedIds: [3, 5],
      status: st(false, true),
      energy: online ? 70 : 12,
    },
    {
      id: 5,
      title: "Telemetry",
      date: "Every 60s",
      content:
        "Reports CPU, memory, and connected-device counts. No file content leaves your network.",
      category: "Metrics",
      icon: Satellite,
      relatedIds: [4, 6],
      status: st(false, true),
      energy: online ? 55 : 12,
    },
    {
      id: 6,
      title: "Auto-update",
      date: "Continuous",
      content:
        "Checks the releases API, verifies, and swaps the binary in place to stay current.",
      category: "Maintenance",
      icon: RefreshCw,
      relatedIds: [5],
      status: st(false, false),
      energy: online ? 30 : 10,
    },
  ];

  return (
    <div className="space-y-6">
      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardContent className="p-6">
          <h2 className="text-lg font-bold tracking-tight">Node lifecycle</h2>
          <p className="mt-1 max-w-2xl text-sm text-muted-foreground">
            Live view of the stages your Office Space Node moves through. Node
            states update from the running relay - click a node to inspect it.
          </p>
        </CardContent>
      </Card>

      <Card className="overflow-hidden border-border/60 bg-enclave-navy/60">
        <div className="relative h-[560px] w-full rounded-lg bg-gradient-to-b from-black/40 to-black/80">
          <RadialOrbitalTimeline timelineData={lifecycle} />
        </div>
      </Card>
    </div>
  );
}
