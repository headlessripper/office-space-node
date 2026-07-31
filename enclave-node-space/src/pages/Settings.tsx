import { motion } from "framer-motion";
import {
  Download,
  Eye,
  EyeOff,
  Power,
  RotateCcw,
  Save,
  ShieldCheck,
} from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useNode } from "@/hooks/use-node";
import { CONFIG_FIELDS, configToEnv } from "@/lib/node-config";
import { NodeConfigPayload } from "@/lib/node-api";
import { DesktopSettings } from "@/components/enclave/desktop-settings";

const EMPTY: NodeConfigPayload = {
  orgKey: "",
  adminKey: "",
  mode: "primary",
  primaryUrl: "",
  host: "",
  port: 47825,
  mgmtPort: 47826,
  apiUrl: "https://zashiron.org",
  licenseFile: "",
  nodeIdFile: "",
};

export default function Settings() {
  const { config, saveConfig, link, desktop } = useNode();
  const [draft, setDraft] = useState<NodeConfigPayload>(config ?? EMPTY);
  const [revealed, setRevealed] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);

  // Sync the editor when the live config arrives / changes.
  useEffect(() => {
    if (config) setDraft(config);
  }, [config]);

  const dirty = JSON.stringify(draft) !== JSON.stringify(config ?? EMPTY);

  function update<K extends keyof NodeConfigPayload>(
    key: K,
    value: NodeConfigPayload[K],
  ) {
    setDraft((d) => ({ ...d, [key]: value }));
  }

  async function persist(restart: boolean) {
    setSaving(true);
    try {
      await saveConfig(draft, restart);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Save failed");
    } finally {
      setSaving(false);
    }
  }

  function exportEnv() {
    const blob = new Blob([configToEnv(draft)], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = ".env";
    a.click();
    URL.revokeObjectURL(url);
    toast.success(".env exported.");
  }

  const primary = CONFIG_FIELDS.filter((f) => !f.advanced);
  const advanced = CONFIG_FIELDS.filter((f) => f.advanced);

  const renderField = (f: (typeof CONFIG_FIELDS)[number]) => {
    const key = f.key as keyof NodeConfigPayload;
    const isSecret = f.secret && !revealed[f.key];
    return (
      <div key={f.key} className="space-y-1.5">
        <div className="flex items-center justify-between">
          <Label htmlFor={f.key} className="text-sm">
            {f.label}
          </Label>
          <code className="text-[10px] text-muted-foreground">{f.env}</code>
        </div>
        <div className="relative">
          <Input
            id={f.key}
            type={isSecret ? "password" : f.numeric ? "number" : "text"}
            value={String(draft[key] ?? "")}
            onChange={(e) =>
              update(
                key,
                (f.numeric
                  ? Number(e.target.value)
                  : e.target.value) as never,
              )
            }
            className={f.secret ? "pr-10 font-mono" : undefined}
          />
          {f.secret && (
            <button
              type="button"
              onClick={() => setRevealed((r) => ({ ...r, [f.key]: !r[f.key] }))}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              aria-label="Toggle visibility"
            >
              {isSecret ? <Eye className="h-4 w-4" /> : <EyeOff className="h-4 w-4" />}
            </button>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{f.help}</p>
      </div>
    );
  };

  return (
    <div className="space-y-6">
      {!desktop && link !== "online" && (
        <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-200">
          Node offline. Settings can't be loaded or saved until the management
          API is reachable.
        </div>
      )}

      <DesktopSettings />

      {/* Mode selector */}
      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardHeader>
          <CardTitle className="text-base font-semibold">Node mode</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 sm:grid-cols-2">
            {(["primary", "branch"] as const).map((m) => (
              <button
                key={m}
                onClick={() => update("mode", m)}
                className={`rounded-xl border p-4 text-left transition-all ${
                  draft.mode === m
                    ? "border-primary/50 bg-primary/10"
                    : "border-border bg-muted/30 hover:border-primary/30"
                }`}
              >
                <div className="flex items-center justify-between">
                  <span className="font-semibold capitalize">{m}</span>
                  {draft.mode === m && (
                    <ShieldCheck className="h-4 w-4 text-primary" />
                  )}
                </div>
                <p className="mt-1 text-xs text-muted-foreground">
                  {m === "primary"
                    ? "Full hub relay for most deployments."
                    : "Transparent per-device proxy to a primary node."}
                </p>
              </button>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardHeader>
          <CardTitle className="text-base font-semibold">Configuration</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-6 md:grid-cols-2">
          {primary.map(renderField)}
        </CardContent>
      </Card>

      <Card className="border-border/60 bg-card/70 backdrop-blur">
        <CardHeader>
          <CardTitle className="text-base font-semibold">
            Advanced &amp; air-gapped
          </CardTitle>
        </CardHeader>
        <CardContent className="grid gap-6 md:grid-cols-2">
          {advanced.map(renderField)}
        </CardContent>
      </Card>

      <motion.div
        initial={{ opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        className="sticky bottom-4 z-10"
      >
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/60 bg-card/90 p-3 backdrop-blur">
          <p className="px-2 text-xs text-muted-foreground">
            {dirty
              ? "Unsaved changes. Config changes apply on the next node restart."
              : "All changes saved. Restart the node to apply."}
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="ghost"
              onClick={() => config && setDraft(config)}
              className="gap-2"
            >
              <RotateCcw className="h-4 w-4" /> Revert
            </Button>
            <Button variant="outline" onClick={exportEnv} className="gap-2">
              <Download className="h-4 w-4" /> Export .env
            </Button>
            <Button
              variant="outline"
              onClick={() => persist(false)}
              disabled={!dirty || saving || (!desktop && link !== "online")}
              className="gap-2"
            >
              <Save className="h-4 w-4" /> Save
            </Button>
            <Button
              onClick={() => persist(true)}
              disabled={saving || (!desktop && link !== "online")}
              className="gap-2"
            >
              <Power className="h-4 w-4" /> Save &amp; Restart
            </Button>
          </div>
        </div>
      </motion.div>
    </div>
  );
}
