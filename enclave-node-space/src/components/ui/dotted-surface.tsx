import { cn } from "@/lib/utils";
import { useTheme } from "next-themes";
import { useEffect, useRef } from "react";

type DottedSurfaceProps = { className?: string };

// A lightweight animated dot field rendered on a single 2D canvas.
//
// This replaces an earlier three.js/WebGL implementation that was heavy on RAM
// and unstable inside the desktop app. It is theme-aware: white dots on the
// dark theme, black dots on the light theme, and it pauses when the window is
// hidden so it costs nothing in the background.
export function DottedSurface({ className }: DottedSurfaceProps) {
  const { resolvedTheme } = useTheme();
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const dpr = Math.min(window.devicePixelRatio || 1, 1.5);
    const gap = 30;
    const radius = 1.4;
    const rgb = resolvedTheme === "light" ? "0,0,0" : "255,255,255";
    const reduced = window.matchMedia(
      "(prefers-reduced-motion: reduce)",
    ).matches;

    let w = 0;
    let h = 0;
    let raf = 0;
    let last = 0;
    let t = 0;
    let running = true;

    const resize = () => {
      w = window.innerWidth;
      h = window.innerHeight;
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
      canvas.style.width = w + "px";
      canvas.style.height = h + "px";
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const amp = 18; // px of wave displacement
    const draw = () => {
      ctx.clearRect(0, 0, w, h);
      // Overscan by two rows/cols each side so the large displacement never
      // leaves gaps at the edges.
      const cols = Math.ceil(w / gap) + 4;
      const rows = Math.ceil(h / gap) + 4;
      for (let i = -2; i < cols; i++) {
        for (let j = -2; j < rows; j++) {
          // Two crossing travelling waves give a fast, turbulent ripple rather
          // than a gentle sway. Dots move and pulse in opacity together.
          const phase = i * 0.55 + j * 0.55;
          const dy =
            Math.sin(phase + t) * amp + Math.sin(j * 0.7 + t * 1.4) * amp * 0.7;
          const dx =
            Math.cos(j * 0.55 + t * 0.9) * amp * 0.9 +
            Math.sin(i * 0.5 + t * 1.1) * amp * 0.5;
          const a = 0.12 + 0.3 * (Math.sin(phase + t * 1.3) * 0.5 + 0.5);
          ctx.beginPath();
          ctx.fillStyle = `rgba(${rgb},${a.toFixed(3)})`;
          ctx.arc(i * gap + dx, j * gap + dy, radius, 0, Math.PI * 2);
          ctx.fill();
        }
      }
    };

    const loop = (now: number) => {
      if (!running) return;
      raf = requestAnimationFrame(loop);
      // Cap at ~30fps to keep CPU/GPU load minimal.
      if (now - last < 33) return;
      last = now;
      t += 0.06;
      draw();
    };

    resize();
    if (reduced) {
      draw();
    } else {
      raf = requestAnimationFrame(loop);
    }

    const onVisibility = () => {
      const wasRunning = running;
      running = !document.hidden && !reduced;
      if (running && !wasRunning) {
        last = 0;
        raf = requestAnimationFrame(loop);
      }
    };

    window.addEventListener("resize", resize);
    document.addEventListener("visibilitychange", onVisibility);

    return () => {
      running = false;
      cancelAnimationFrame(raf);
      window.removeEventListener("resize", resize);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [resolvedTheme]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className={cn("pointer-events-none fixed inset-0 z-0", className)}
    />
  );
}
