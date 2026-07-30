import { Minus, Square, Copy, X } from "lucide-react";
import { useEffect, useState } from "react";
import { EnclaveMark } from "@/components/enclave/logo";
import { desktop } from "@/lib/desktop";
import { useNode } from "@/hooks/use-node";
import { cn } from "@/lib/utils";

// Custom frameless title bar for the Windows desktop build. The bar itself is a
// drag region; the controls opt out via the no-drag class.
export function TitleBar() {
  const { nodeProc, link } = useNode();
  const [maximized, setMaximized] = useState(false);

  useEffect(() => {
    if (!desktop) return;
    desktop.window.isMaximized().then(setMaximized);
    return desktop.window.onMaximized(setMaximized);
  }, []);

  if (!desktop) return null;

  const running = nodeProc?.running;
  const dot = running
    ? link === "online"
      ? "bg-emerald-500"
      : "bg-amber-500"
    : "bg-red-500";
  const label = running
    ? link === "online"
      ? "Node online"
      : "Node starting"
    : "Node stopped";

  const btn =
    "flex h-full w-12 items-center justify-center text-muted-foreground transition-colors [-webkit-app-region:no-drag]";

  return (
    <div
      className="flex h-10 shrink-0 select-none items-center justify-between border-b border-border/60 bg-background/95 pl-3 [-webkit-app-region:drag]"
    >
      <div className="flex items-center gap-2">
        <EnclaveMark className="h-5 w-5 text-foreground" />
        <span className="text-xs font-semibold tracking-tight">
          Enclave Node Space
        </span>
        <span className="ml-3 flex items-center gap-1.5 rounded-full border border-border/60 px-2 py-0.5 text-[10px] text-muted-foreground">
          <span className={cn("h-1.5 w-1.5 rounded-full", dot)} />
          {label}
        </span>
      </div>

      <div className="flex h-full items-center">
        <button
          className={cn(btn, "hover:bg-muted hover:text-foreground")}
          onClick={() => desktop!.window.minimize()}
          aria-label="Minimize"
        >
          <Minus className="h-4 w-4" />
        </button>
        <button
          className={cn(btn, "hover:bg-muted hover:text-foreground")}
          onClick={() => desktop!.window.toggleMaximize()}
          aria-label="Maximize"
        >
          {maximized ? (
            <Copy className="h-3.5 w-3.5 -scale-x-100" />
          ) : (
            <Square className="h-3.5 w-3.5" />
          )}
        </button>
        <button
          className={cn(btn, "hover:bg-destructive hover:text-destructive-foreground")}
          onClick={() => desktop!.window.close()}
          aria-label="Close"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
    </div>
  );
}
