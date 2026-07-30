import { motion } from "framer-motion";
import {
  GitBranch,
  LayoutDashboard,
  LogOut,
  type LucideIcon,
  Orbit,
  ScrollText,
  Settings as SettingsIcon,
  Users,
} from "lucide-react";
import { EnclaveWordmark } from "@/components/enclave/logo";
import { ThemeToggle } from "@/components/enclave/theme-toggle";
import { Badge } from "@/components/ui/badge";
import { useNode, type LinkState } from "@/hooks/use-node";
import { cn } from "@/lib/utils";

export type ViewId =
  | "overview"
  | "connections"
  | "workflow"
  | "timeline"
  | "logs"
  | "settings";

const NAV: { id: ViewId; label: string; icon: LucideIcon }[] = [
  { id: "overview", label: "Overview", icon: LayoutDashboard },
  { id: "connections", label: "Connections", icon: Users },
  { id: "workflow", label: "Workflow", icon: GitBranch },
  { id: "timeline", label: "Lifecycle", icon: Orbit },
  { id: "logs", label: "Logs", icon: ScrollText },
  { id: "settings", label: "Settings", icon: SettingsIcon },
];

const LINK_META: Record<LinkState, { label: string; dot: string }> = {
  online: { label: "Online", dot: "bg-emerald-500" },
  connecting: { label: "Connecting", dot: "bg-amber-500 animate-pulse" },
  offline: { label: "Offline", dot: "bg-red-500" },
};

function LinkPill({ link }: { link: LinkState }) {
  const m = LINK_META[link];
  return (
    <div className="flex items-center gap-2 rounded-full border border-border/60 bg-card/60 px-3 py-1.5 text-xs font-medium">
      <span className={cn("h-2 w-2 rounded-full", m.dot)} />
      {m.label}
    </div>
  );
}

export function Shell({
  view,
  onNavigate,
  onExit,
  children,
}: {
  view: ViewId;
  onNavigate: (v: ViewId) => void;
  onExit: () => void;
  children: React.ReactNode;
}) {
  const { link, status, connections } = useNode();
  const active = NAV.find((n) => n.id === view);

  return (
    <div className="flex min-h-screen">
      {/* Sidebar */}
      <aside className="sticky top-0 hidden h-screen w-64 shrink-0 flex-col border-r border-border/60 bg-card/40 backdrop-blur-xl md:flex">
        <div className="flex h-16 items-center border-b border-border/60 px-5">
          <EnclaveWordmark />
        </div>
        <nav className="flex-1 space-y-1 p-3">
          {NAV.map((item) => {
            const isActive = item.id === view;
            const Icon = item.icon;
            return (
              <button
                key={item.id}
                onClick={() => onNavigate(item.id)}
                className={cn(
                  "relative flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition-colors",
                  isActive
                    ? "text-foreground"
                    : "text-muted-foreground hover:bg-muted/40 hover:text-foreground",
                )}
              >
                {isActive && (
                  <motion.span
                    layoutId="nav-active"
                    className="absolute inset-0 rounded-lg border border-primary/40 bg-primary/10"
                    transition={{ type: "spring", stiffness: 400, damping: 32 }}
                  />
                )}
                <Icon className="relative h-4 w-4" />
                <span className="relative">{item.label}</span>
                {item.id === "connections" && connections.length > 0 && (
                  <Badge className="relative ml-auto h-5 min-w-5 justify-center px-1.5 text-[10px]">
                    {connections.length}
                  </Badge>
                )}
              </button>
            );
          })}
        </nav>
        <div className="space-y-3 border-t border-border/60 p-4">
          <div className="rounded-lg border border-border/60 bg-muted/20 p-3 text-xs">
            <div className="text-muted-foreground">Managing node</div>
            <div className="mt-0.5 truncate font-mono font-medium">
              {status?.nodeId ?? "-"}
            </div>
          </div>
          <button
            onClick={onExit}
            className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm text-muted-foreground transition-colors hover:bg-muted/40 hover:text-foreground"
          >
            <LogOut className="h-4 w-4" /> Exit console
          </button>
        </div>
      </aside>

      {/* Main */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-16 items-center justify-between border-b border-border/60 bg-background/70 px-5 backdrop-blur-xl">
          <div className="flex items-center gap-3">
            <div className="md:hidden">
              <EnclaveWordmark />
            </div>
            <div className="hidden md:block">
              <h1 className="text-lg font-bold tracking-tight">
                {active?.label}
              </h1>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <LinkPill link={link} />
            <ThemeToggle />
          </div>
        </header>

        {/* Mobile nav */}
        <div className="flex gap-1 overflow-x-auto border-b border-border/60 bg-card/30 p-2 md:hidden">
          {NAV.map((item) => {
            const Icon = item.icon;
            return (
              <button
                key={item.id}
                onClick={() => onNavigate(item.id)}
                className={cn(
                  "flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium",
                  item.id === view
                    ? "bg-primary/10 text-primary"
                    : "text-muted-foreground",
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                {item.label}
              </button>
            );
          })}
        </div>

        <main className="mx-auto w-full max-w-6xl flex-1 p-5 md:p-8">
          <motion.div
            key={view}
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3 }}
          >
            {children}
          </motion.div>
        </main>
      </div>
    </div>
  );
}
