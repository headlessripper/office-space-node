import { Boxes, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useNode } from "@/hooks/use-node";
import { Service } from "@/lib/node-api";

const BLANK: Partial<Service> = {
  name: "",
  kind: "http",
  baseUrl: "",
  authHeader: "",
  authValue: "",
  description: "",
  headers: null,
};

export function ServicesManager({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const { services, saveService, deleteService } = useNode();
  const [editing, setEditing] = useState<Partial<Service> | null>(null);
  const [headersText, setHeadersText] = useState("");
  const [busy, setBusy] = useState(false);

  function startNew() {
    setEditing({ ...BLANK });
    setHeadersText("");
  }
  function startEdit(s: Service) {
    setEditing({ ...s });
    setHeadersText(s.headers ? JSON.stringify(s.headers, null, 2) : "");
  }

  async function save() {
    if (!editing?.name || !editing?.baseUrl) {
      toast.error("Name and Base URL are required.");
      return;
    }
    let headers: Record<string, string> | null = null;
    if (headersText.trim()) {
      try {
        headers = JSON.parse(headersText);
      } catch {
        toast.error("Headers must be valid JSON.");
        return;
      }
    }
    setBusy(true);
    try {
      await saveService({ ...editing, headers });
      toast.success("Service saved.");
      setEditing(null);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Save failed");
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: string) {
    try {
      await deleteService(id);
      toast.success("Service removed.");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Delete failed");
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Boxes className="h-5 w-5 text-primary" /> Connected services
          </DialogTitle>
          <DialogDescription>
            Register the external systems your workflows call, such as any HTTP/REST
            endpoint (Slack, a CRM, an internal microservice). These become the
            action blocks in the workflow builder.
          </DialogDescription>
        </DialogHeader>

        {editing ? (
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label>Name</Label>
                <Input
                  value={editing.name ?? ""}
                  onChange={(e) =>
                    setEditing((s) => ({ ...s, name: e.target.value }))
                  }
                  placeholder="Slack alerts"
                />
              </div>
              <div className="space-y-1.5">
                <Label>Kind</Label>
                <Input
                  value={editing.kind ?? "http"}
                  onChange={(e) =>
                    setEditing((s) => ({ ...s, kind: e.target.value }))
                  }
                  placeholder="http"
                />
              </div>
            </div>
            <div className="space-y-1.5">
              <Label>Base URL</Label>
              <Input
                value={editing.baseUrl ?? ""}
                onChange={(e) =>
                  setEditing((s) => ({ ...s, baseUrl: e.target.value }))
                }
                placeholder="https://hooks.slack.com/services/XXX"
                className="font-mono"
              />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label>Auth header</Label>
                <Input
                  value={editing.authHeader ?? ""}
                  onChange={(e) =>
                    setEditing((s) => ({ ...s, authHeader: e.target.value }))
                  }
                  placeholder="Authorization"
                />
              </div>
              <div className="space-y-1.5">
                <Label>Auth value</Label>
                <Input
                  value={editing.authValue ?? ""}
                  onChange={(e) =>
                    setEditing((s) => ({ ...s, authValue: e.target.value }))
                  }
                  placeholder="Bearer xoxb-..."
                  className="font-mono"
                />
              </div>
            </div>
            <div className="space-y-1.5">
              <Label>Default headers (JSON, optional)</Label>
              <Textarea
                value={headersText}
                onChange={(e) => setHeadersText(e.target.value)}
                placeholder='{ "X-Custom": "value" }'
                className="font-mono text-xs"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Description</Label>
              <Input
                value={editing.description ?? ""}
                onChange={(e) =>
                  setEditing((s) => ({ ...s, description: e.target.value }))
                }
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setEditing(null)}>
                Cancel
              </Button>
              <Button onClick={save} disabled={busy}>
                {busy ? "Saving..." : "Save service"}
              </Button>
            </div>
          </div>
        ) : (
          <div className="space-y-3">
            <div className="max-h-[340px] space-y-2 overflow-auto pr-1">
              {services.length === 0 && (
                <div className="rounded-lg border border-dashed border-border/60 p-8 text-center text-sm text-muted-foreground">
                  No services yet. Add one to start building workflows.
                </div>
              )}
              {services.map((s) => (
                <div
                  key={s.id}
                  className="flex items-center justify-between gap-3 rounded-lg border border-border/60 bg-muted/20 p-3"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate font-medium">{s.name}</span>
                      <Badge variant="outline" className="border-border/60 text-[10px]">
                        {s.kind}
                      </Badge>
                    </div>
                    <div className="truncate font-mono text-xs text-muted-foreground">
                      {s.baseUrl}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    <Button variant="ghost" size="icon" onClick={() => startEdit(s)}>
                      <Pencil className="h-4 w-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={() => remove(s.id)}
                      className="text-destructive hover:text-destructive"
                    >
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
            <Button onClick={startNew} className="w-full gap-2">
              <Plus className="h-4 w-4" /> Add service
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
