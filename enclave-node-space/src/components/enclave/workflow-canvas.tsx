import { motion, type PanInfo } from "framer-motion";
import { useRef, useState } from "react";
import {
  Boxes,
  Clock,
  MousePointerClick,
  Pencil,
  Radio,
  Trash2,
  Webhook,
  Zap,
} from "lucide-react";
import { Service, Workflow, WorkflowNode } from "@/lib/node-api";
import { cn } from "@/lib/utils";

const NODE_WIDTH = 210;
const NODE_HEIGHT = 96;

function triggerIcon(type: string) {
  switch (type) {
    case "event":
      return Radio;
    case "schedule":
      return Clock;
    case "webhook":
      return Webhook;
    default:
      return MousePointerClick;
  }
}

function Edge({
  from,
  to,
  nodes,
}: {
  from: string;
  to: string;
  nodes: WorkflowNode[];
}) {
  const a = nodes.find((n) => n.id === from);
  const b = nodes.find((n) => n.id === to);
  if (!a || !b) return null;
  const sx = a.position.x + NODE_WIDTH;
  const sy = a.position.y + NODE_HEIGHT / 2;
  const ex = b.position.x;
  const ey = b.position.y + NODE_HEIGHT / 2;
  const c1 = sx + (ex - sx) * 0.5;
  const c2 = ex - (ex - sx) * 0.5;
  return (
    <path
      d={`M${sx},${sy} C${c1},${sy} ${c2},${ey} ${ex},${ey}`}
      fill="none"
      stroke="hsl(var(--primary))"
      strokeWidth={2}
      strokeDasharray="6,6"
      strokeLinecap="round"
      opacity={0.5}
    />
  );
}

export function WorkflowCanvas({
  workflow,
  services,
  onMoveNode,
  onEditNode,
  onDeleteNode,
}: {
  workflow: Workflow;
  services: Service[];
  onMoveNode: (id: string, x: number, y: number) => void;
  onEditNode: (node: WorkflowNode) => void;
  onDeleteNode: (id: string) => void;
}) {
  const dragStart = useRef<{ x: number; y: number } | null>(null);
  const [dragging, setDragging] = useState<string | null>(null);

  const maxX = Math.max(
    600,
    ...workflow.nodes.map((n) => n.position.x + NODE_WIDTH + 60),
  );
  const maxY = Math.max(
    360,
    ...workflow.nodes.map((n) => n.position.y + NODE_HEIGHT + 60),
  );

  return (
    <div
      className="relative h-[440px] w-full overflow-auto rounded-xl border border-border/40 bg-background/40"
      style={{ backgroundImage: "radial-gradient(hsl(var(--border)/0.5) 1px, transparent 1px)", backgroundSize: "22px 22px" }}
    >
      <div className="relative" style={{ minWidth: maxX, minHeight: maxY }}>
        <svg
          className="pointer-events-none absolute left-0 top-0"
          width={maxX}
          height={maxY}
          style={{ overflow: "visible" }}
        >
          {workflow.connections.map((c) => (
            <Edge key={`${c.from}-${c.to}`} from={c.from} to={c.to} nodes={workflow.nodes} />
          ))}
        </svg>

        {workflow.nodes.map((node) => {
          const isTrigger = node.type === "trigger";
          const svc = services.find((s) => s.id === node.serviceId);
          const Icon = isTrigger ? triggerIcon(workflow.trigger.type) : Zap;
          return (
            <motion.div
              key={node.id}
              drag
              dragMomentum={false}
              onDragStart={() => {
                setDragging(node.id);
                dragStart.current = { x: node.position.x, y: node.position.y };
              }}
              onDrag={(_: unknown, info: PanInfo) => {
                if (!dragStart.current) return;
                onMoveNode(
                  node.id,
                  Math.max(0, dragStart.current.x + info.offset.x),
                  Math.max(0, dragStart.current.y + info.offset.y),
                );
              }}
              onDragEnd={() => {
                setDragging(null);
                dragStart.current = null;
              }}
              style={{ x: node.position.x, y: node.position.y, width: NODE_WIDTH, transformOrigin: "0 0" }}
              className="absolute cursor-grab active:cursor-grabbing"
              whileDrag={{ scale: 1.03, zIndex: 40 }}
            >
              <div
                className={cn(
                  "group/node relative rounded-xl border bg-card/90 p-3 backdrop-blur transition-shadow",
                  isTrigger
                    ? "border-primary/50"
                    : "border-border hover:border-primary/40",
                  dragging === node.id && "shadow-xl ring-2 ring-primary/40",
                )}
              >
                <div className="flex items-center gap-2">
                  <div
                    className={cn(
                      "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border",
                      isTrigger
                        ? "border-primary/40 bg-primary/10 text-primary"
                        : "border-border bg-muted/40 text-foreground/70",
                    )}
                  >
                    <Icon className="h-4 w-4" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="text-[9px] uppercase tracking-[0.18em] text-muted-foreground">
                      {isTrigger ? `${workflow.trigger.type} trigger` : node.method || "POST"}
                    </div>
                    <div className="truncate text-xs font-semibold">{node.title}</div>
                  </div>
                  {!isTrigger && (
                    <div className="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-hover/node:opacity-100">
                      <button
                        onClick={() => onEditNode(node)}
                        className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
                      >
                        <Pencil className="h-3.5 w-3.5" />
                      </button>
                      <button
                        onClick={() => onDeleteNode(node.id)}
                        className="rounded p-1 text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  )}
                </div>
                <div className="mt-2 flex items-center gap-1.5 truncate text-[10px] text-muted-foreground">
                  {isTrigger ? (
                    <span className="truncate">
                      {workflow.trigger.type === "event"
                        ? workflow.trigger.event || "any event"
                        : workflow.trigger.type === "schedule"
                          ? `every ${workflow.trigger.intervalSeconds}s`
                          : workflow.trigger.type === "webhook"
                            ? `/api/hooks/${workflow.trigger.webhookPath || "..."}`
                            : "run on demand"}
                    </span>
                  ) : (
                    <>
                      <Boxes className="h-3 w-3 shrink-0" />
                      <span className="truncate">
                        {svc ? `${svc.name} ${node.path}` : "no service"}
                      </span>
                    </>
                  )}
                </div>
              </div>
            </motion.div>
          );
        })}
      </div>
    </div>
  );
}
