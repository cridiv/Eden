"use client";

import { useEffect, useRef } from "react";

type HoloMosaicProps = {
  className?: string;
};

type Ripple = {
  x: number;
  y: number;
  t: number;
};

const PALETTE: Array<[number, number, number]> = [
  [11, 35, 23],   // night-2
  [14, 46, 29],   // night-3
  [21, 82, 56],   // forest-deep
  [31, 107, 74],  // forest
  [49, 199, 118], // leaf-bright
  [140, 240, 176],// leaf-glow
  [217, 164, 65], // gold
];

function lerpColor(t: number): string {
  const clamped = Math.max(0, Math.min(1, t));
  const scaled = clamped * (PALETTE.length - 1);
  const idx = Math.min(Math.floor(scaled), PALETTE.length - 2);
  const f = scaled - idx;
  const a = PALETTE[idx];
  const b = PALETTE[idx + 1];
  const r = Math.round(a[0] + (b[0] - a[0]) * f);
  const g = Math.round(a[1] + (b[1] - a[1]) * f);
  const bl = Math.round(a[2] + (b[2] - a[2]) * f);
  return `rgb(${r},${g},${bl})`;
}

export default function HoloMosaic({ className = "" }: HoloMosaicProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d", { alpha: false });
    if (!ctx) return;

    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const isLowEnd =
      typeof navigator !== "undefined" &&
      ((navigator.hardwareConcurrency && navigator.hardwareConcurrency <= 4) ||
        window.innerWidth < 768);

    const tileSize = isLowEnd ? 56 : 44;
    const gap = 3;
    const maxDpr = isLowEnd ? 1 : Math.min(window.devicePixelRatio || 1, 1.5);
    const frameInterval = isLowEnd ? 1000 / 24 : 1000 / 36;

    let width = 0;
    let height = 0;
    let cols = 0;
    let rows = 0;
    let raf = 0;
    let lastDraw = 0;
    let inView = true;
    let pageVisible = document.visibilityState === "visible";
    const ripples: Ripple[] = [];
    const pointer = { x: -1, y: -1, active: false };

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      width = Math.max(1, Math.floor(rect.width));
      height = Math.max(1, Math.floor(rect.height));
      canvas.width = Math.floor(width * maxDpr);
      canvas.height = Math.floor(height * maxDpr);
      ctx.setTransform(maxDpr, 0, 0, maxDpr, 0, 0);
      cols = Math.ceil(width / tileSize);
      rows = Math.ceil(height / tileSize);
    };

    const draw = (now: number) => {
      const time = now * 0.00055;
      ctx.fillStyle = "#07140e";
      ctx.fillRect(0, 0, width, height);

      const radius = 3;
      const cell = tileSize - gap;

      for (let r = 0; r < rows; r++) {
        const y = r * tileSize;
        for (let c = 0; c < cols; c++) {
          const x = c * tileSize;
          const cx = x + tileSize * 0.5;
          const cy = y + tileSize * 0.5;

          const nx = c / Math.max(cols, 1);
          const ny = r / Math.max(rows, 1);

          // Diagonal holographic band sweep
          const band =
            Math.sin((nx * 3.1 + ny * 1.9 - time * 1.4) * Math.PI) * 0.5 + 0.5;
          let energy = band * 0.42;

          // Subtle rightward bias so text side stays calm and legible
          energy *= 0.28 + nx * 0.85;

          // Pointer lift (desktop)
          if (pointer.active) {
            const dx = cx - pointer.x;
            const dy = cy - pointer.y;
            const d2 = dx * dx + dy * dy;
            if (d2 < 32000) {
              energy += (1 - d2 / 32000) * 0.35;
            }
          }

          // Click wave ripples
          for (let i = 0; i < ripples.length; i++) {
            const rp = ripples[i];
            const age = (now - rp.t) * 0.001;
            const dist = Math.hypot(cx - rp.x, cy - rp.y);
            const waveFront = age * 360;
            const diff = Math.abs(dist - waveFront);
            if (diff < 64 && age < 2.2) {
              energy += (1 - diff / 64) * (1 - age / 2.2) * 0.55;
            }
          }

          // Keep base tiles quiet & dark
          const colorT = Math.min(0.88, Math.max(0.02, energy * 0.82));
          ctx.fillStyle = lerpColor(colorT);

          // Crisp rounded tile
          ctx.beginPath();
          ctx.roundRect(x, y, cell, cell, radius);
          ctx.fill();
        }
      }

      // Prune expired ripples
      for (let i = ripples.length - 1; i >= 0; i--) {
        if (now - ripples[i].t > 2200) ripples.splice(i, 1);
      }
    };

    const tick = (now: number) => {
      if (!inView || !pageVisible || mq.matches) {
        raf = 0;
        return;
      }
      if (now - lastDraw >= frameInterval) {
        lastDraw = now;
        draw(now);
      }
      raf = window.requestAnimationFrame(tick);
    };

    const start = () => {
      if (!raf && inView && pageVisible && !mq.matches) {
        raf = window.requestAnimationFrame(tick);
      }
    };

    const onPointerMove = (e: PointerEvent) => {
      if (isLowEnd) return;
      const rect = canvas.getBoundingClientRect();
      pointer.x = e.clientX - rect.left;
      pointer.y = e.clientY - rect.top;
      pointer.active = true;
    };

    const onPointerLeave = () => {
      pointer.active = false;
    };

    const onClick = (e: MouseEvent) => {
      const rect = canvas.getBoundingClientRect();
      ripples.push({
        x: e.clientX - rect.left,
        y: e.clientY - rect.top,
        t: performance.now(),
      });
      if (ripples.length > 3) ripples.shift();
      if (mq.matches) draw(performance.now());
    };

    const onVisibility = () => {
      pageVisible = document.visibilityState === "visible";
      if (pageVisible) start();
    };

    const observer = new IntersectionObserver(
      (entries) => {
        inView = entries[0]?.isIntersecting ?? true;
        if (inView) start();
      },
      { threshold: 0.05 },
    );

    const onResize = () => {
      resize();
      draw(performance.now());
    };

    resize();
    draw(performance.now());
    observer.observe(canvas);
    window.addEventListener("resize", onResize, { passive: true });
    document.addEventListener("visibilitychange", onVisibility);

    const parent = canvas.parentElement;
    parent?.addEventListener("pointermove", onPointerMove, { passive: true });
    parent?.addEventListener("pointerleave", onPointerLeave, { passive: true });
    parent?.addEventListener("click", onClick);

    if (!mq.matches) start();

    return () => {
      if (raf) window.cancelAnimationFrame(raf);
      observer.disconnect();
      window.removeEventListener("resize", onResize);
      document.removeEventListener("visibilitychange", onVisibility);
      parent?.removeEventListener("pointermove", onPointerMove);
      parent?.removeEventListener("pointerleave", onPointerLeave);
      parent?.removeEventListener("click", onClick);
    };
  }, []);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className={`block h-full w-full ${className}`}
    />
  );
}
