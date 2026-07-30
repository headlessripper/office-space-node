import { LogIn, MonitorPlay, Play, Power, Square } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { desktop } from "@/lib/desktop";
import { useNode } from "@/hooks/use-node";

// Desktop-only controls: run the bundled node, launch on login, and auto-start
// the relay when the app opens. Renders nothing in the browser build.
export function DesktopSettings() {
  const { nodeProc, startNode, stopNode, restart } = useNode();
  const [launchOnLogin, setLaunchOnLogin] = useState(false);
  const [autoStartNode, setAutoStartNode] = useState(true);
  const [userDataDir, setUserDataDir] = useState("");

  useEffect(() => {
    if (!desktop) return;
    desktop.autostart.get().then(setLaunchOnLogin);
    desktop.settings.get().then((s) => setAutoStartNode(s.autoStartNode));
    desktop.appInfo().then((i) => setUserDataDir(i.userDataDir));
  }, []);

  if (!desktop) return null;
  const running = nodeProc?.running;

  return (
    <Card className="border-border/60 bg-card/70 backdrop-blur">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base font-semibold">
          <MonitorPlay className="h-4 w-4 text-primary" /> Desktop &amp; startup
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-5">
        <div className="flex flex-wrap items-center gap-3">
          {running ? (
            <>
              <Button variant="outline" onClick={stopNode} className="gap-2">
                <Square className="h-4 w-4" /> Stop node
              </Button>
              <Button onClick={restart} className="gap-2">
                <Power className="h-4 w-4" /> Restart node
              </Button>
            </>
          ) : (
            <Button onClick={startNode} className="gap-2">
              <Play className="h-4 w-4" /> Start node
            </Button>
          )}
          <span className="text-sm text-muted-foreground">
            {running
              ? `Running (pid ${nodeProc?.pid})`
              : nodeProc?.error
                ? nodeProc.error
                : "Stopped"}
          </span>
        </div>

        <label className="flex items-center justify-between gap-4 rounded-lg border border-border/50 bg-muted/20 p-3">
          <span className="flex items-center gap-2 text-sm">
            <LogIn className="h-4 w-4 text-muted-foreground" />
            <span>
              Launch Enclave Node Space on Windows login
              <span className="block text-xs text-muted-foreground">
                Starts automatically when you sign in.
              </span>
            </span>
          </span>
          <Switch
            checked={launchOnLogin}
            onCheckedChange={async (v) => {
              const result = await desktop!.autostart.set(v);
              setLaunchOnLogin(result);
              toast.success(result ? "Will launch on login." : "Login launch off.");
            }}
          />
        </label>

        <label className="flex items-center justify-between gap-4 rounded-lg border border-border/50 bg-muted/20 p-3">
          <span className="flex items-center gap-2 text-sm">
            <Power className="h-4 w-4 text-muted-foreground" />
            <span>
              Start the node when the app opens
              <span className="block text-xs text-muted-foreground">
                Bring the relay up automatically on launch.
              </span>
            </span>
          </span>
          <Switch
            checked={autoStartNode}
            onCheckedChange={async (v) => {
              const s = await desktop!.settings.set({ autoStartNode: v });
              setAutoStartNode(s.autoStartNode);
            }}
          />
        </label>

        {userDataDir && (
          <p className="text-xs text-muted-foreground">
            Config and workflows are stored in{" "}
            <code className="break-all">{userDataDir}</code>
          </p>
        )}
      </CardContent>
    </Card>
  );
}
