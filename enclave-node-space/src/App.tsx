import { AnimatePresence, motion } from "framer-motion";
import { useState } from "react";
import { TooltipProvider } from "@/components/ui/tooltip";
import { DottedSurface } from "@/components/ui/dotted-surface";
import { isDesktop } from "@/lib/desktop";
import { NodeProvider } from "@/hooks/use-node";
import { Shell, type ViewId } from "@/components/enclave/shell";
import { TitleBar } from "@/components/enclave/titlebar";
import Landing from "@/pages/Landing";
import Overview from "@/pages/Overview";
import Connections from "@/pages/Connections";
import Workflow from "@/pages/Workflow";
import Timeline from "@/pages/Timeline";
import Logs from "@/pages/Logs";
import Settings from "@/pages/Settings";

const VIEWS: Record<ViewId, React.ComponentType> = {
  overview: Overview,
  connections: Connections,
  workflow: Workflow,
  timeline: Timeline,
  logs: Logs,
  settings: Settings,
};

export default function App() {
  // The desktop app boots straight into the console (no heavy WebGL splash);
  // the web build keeps the landing hero.
  const [entered, setEntered] = useState(isDesktop);
  const [view, setView] = useState<ViewId>("overview");
  const ActiveView = VIEWS[view];

  return (
    <TooltipProvider delayDuration={200}>
      <NodeProvider>
        <div className="flex h-screen flex-col overflow-hidden">
          <TitleBar />
          <div className="relative flex-1 overflow-y-auto">
        <AnimatePresence mode="wait">
          {!entered ? (
            <motion.div
              key="landing"
              exit={{ opacity: 0, scale: 0.98 }}
              transition={{ duration: 0.4 }}
            >
              <Landing onEnter={() => setEntered(true)} />
            </motion.div>
          ) : (
            <motion.div
              key="console"
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              transition={{ duration: 0.4 }}
              className="relative min-h-screen"
            >
              {/* Subtle animated Enclave backdrop behind the whole console */}
              <DottedSurface />
              <div className="relative z-10">
                <Shell
                  view={view}
                  onNavigate={setView}
                  onExit={() => setEntered(false)}
                >
                  <ActiveView />
                </Shell>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
          </div>
        </div>
      </NodeProvider>
    </TooltipProvider>
  );
}
