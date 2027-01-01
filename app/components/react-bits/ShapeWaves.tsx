"use client";

import { useEffect, useRef } from "react";

type ShapeWavesProps = {
  wordmark?: string;
  className?: string;
};

const SHAPES = [0, 1, 2]; // 0: circle, 1: square, 2: triangle
const COLORS = ["#1f6b4a", "#31c776", "#8cf0b0", "#d9a441"];

export default function ShapeWaves({
  wordmark = "Eden",
  className = "",
}: ShapeWavesProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const isMobile = window.innerWidth < 768;
    const dpr = isMobile ? 1 : Math.min(window.devicePixelRatio || 1, 1.5);
    const cell = isMobile ? 16 : 14;

    let width = 0;
    let height = 0;
    let raf = 0;
    let lastDraw = 0;
    let inView = true;
    let visible = document.visibilityState === "visible";

    // Offscreen mask canvas for crisp half-cropped wordmark cutout
    const maskCanvas = document.createElement("canvas");
    const maskCtx = maskCanvas.getContext("2d");
    let maskData: Uint8ClampedArray | null = null;

    const resolveFontFamily = () => {
      const fromBody = getComputedStyle(document.documentElement)
        .getPropertyValue("--font-eleko")
        .trim();
      if (fromBody) return `${fromBody}, system-ui, sans-serif`;
      return `${getComputedStyle(document.body).fontFamily || "system-ui, sans-serif"}`;
    };

    const buildMask = () => {
      if (!maskCtx) return;
      maskCanvas.width = width;
      maskCanvas.height = height;
      maskCtx.clearRect(0, 0, width, height);
      maskCtx.fillStyle = "#ffffff";

      // Size large enough to read unmistakably across mobile & desktop
      const fontSize = Math.max(88, Math.min(width * 0.34, height * 1.55));
      maskCtx.font = `700 ${fontSize}px ${resolveFontFamily()}`;
      maskCtx.textAlign = "center";
      maskCtx.textBaseline = "alphabetic";
      // Push baseline below bottom edge so letters appear cleanly half-cropped
      maskCtx.fillText(wordmark, width * 0.5, height + fontSize * 0.28);
      maskData = maskCtx.getImageData(0, 0, width, height).data;
    };

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      width = Math.max(1, Math.floor(rect.width));
      height = Math.max(1, Math.floor(rect.height));
      canvas.width = Math.floor(width * dpr);
      canvas.height = Math.floor(height * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      buildMask();
    };

    const draw = (now: number) => {
      const t = now * 0.0012;
      ctx.fillStyle = "#07140e";
      ctx.fillRect(0, 0, width, height);

      const cols = Math.ceil(width / cell);
      const rows = Math.ceil(height / cell);

      for (let r = 0; r < rows; r++) {
        const y = r * cell + cell * 0.5;
        const ny = r / Math.max(rows, 1);
        const fade = Math.min(1, 0.22 + Math.pow(ny, 0.65) * 0.85);
        const py = Math.min(height - 1, Math.floor(y));

        for (let c = 0; c < cols; c++) {
          const x = c * cell + cell * 0.5;
          const px = Math.min(width - 1, Math.floor(x));
          const inText = maskData ? maskData[(py * width + px) * 4 + 3] > 90 : false;

          const wave =
            Math.sin(c * 0.16 + r * 0.12 - t * 1.4) * 0.5 +
            Math.cos(c * 0.08 - r * 0.18 + t * 0.9) * 0.5;
          const pulse = (wave * 0.5 + 0.5) * fade;

          const shapeIdx = SHAPES[(c + r * 2) % 3];
          const size = inText
            ? Math.max(1.2, cell * 0.18 * (0.5 + pulse * 0.5))
            : Math.max(2.0, cell * 0.42 * (0.45 + pulse * 0.55));

          if (inText) {
            ctx.fillStyle = "#0b2317";
            ctx.globalAlpha = 0.5;
          } else {
            ctx.fillStyle = COLORS[(c * 3 + r) % COLORS.length];
            ctx.globalAlpha = 0.26 + pulse * 0.72;
          }

          if (shapeIdx === 0) {
            ctx.beginPath();
            ctx.arc(x, y, size * 0.52, 0, Math.PI * 2);
            ctx.fill();
          } else if (shapeIdx === 1) {
            ctx.fillRect(x - size * 0.48, y - size * 0.48, size * 0.96, size * 0.96);
          } else {
            ctx.beginPath();
            ctx.moveTo(x, y - size * 0.54);
            ctx.lineTo(x + size * 0.54, y + size * 0.44);
            ctx.lineTo(x - size * 0.54, y + size * 0.44);
            ctx.closePath();
            ctx.fill();
          }
        }
      }
      ctx.globalAlpha = 1;
    };

    const tick = (now: number) => {
      if (!inView || !visible || mq.matches) {
        raf = 0;
        return;
      }
      if (now - lastDraw >= 1000 / 24) {
        lastDraw = now;
        draw(now);
      }
      raf = window.requestAnimationFrame(tick);
    };

    const start = () => {
      if (!raf && inView && visible && !mq.matches) {
        raf = window.requestAnimationFrame(tick);
      }
    };

    const observer = new IntersectionObserver(
      (entries) => {
        inView = entries[0]?.isIntersecting ?? true;
        if (inView) start();
      },
      { threshold: 0.02 },
    );

    const onVisibility = () => {
      visible = document.visibilityState === "visible";
      if (visible) start();
    };

    const onResize = () => {
      resize();
      draw(performance.now());
    };

    resize();
    draw(performance.now());
    // Rebuild mask once webfont finishes loading so Eleko renders properly
    document.fonts?.ready.then(() => {
      buildMask();
      draw(performance.now());
    });

    observer.observe(canvas);
    window.addEventListener("resize", onResize, { passive: true });
    document.addEventListener("visibilitychange", onVisibility);
    start();

    return () => {
      if (raf) window.cancelAnimationFrame(raf);
      observer.disconnect();
      window.removeEventListener("resize", onResize);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [wordmark]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className={`block h-full w-full ${className}`}
    />
  );
}
