"use client";

import { useEffect, useRef } from "react";

type GradientWavesProps = {
  className?: string;
  horizonColor?: string;
  waveColor?: string;
};

export default function GradientWaves({
  className = "",
  horizonColor = "#0b2317",
  waveColor = "#31c776",
}: GradientWavesProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    let width = 0;
    let height = 0;
    let raf = 0;
    let inView = true;
    let visible = document.visibilityState === "visible";

    const dpr = Math.min(window.devicePixelRatio || 1, 1.5);

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      width = Math.max(1, Math.floor(rect.width));
      height = Math.max(1, Math.floor(rect.height));
      canvas.width = Math.floor(width * dpr);
      canvas.height = Math.floor(height * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const draw = (now: number) => {
      const t = now * 0.00045;
      ctx.fillStyle = horizonColor;
      ctx.fillRect(0, 0, width, height);

      const layers = [
        { amp: 24, freq: 1.5, speed: 0.9, base: 0.56, color: "#0e2e1d", glow: "rgba(49,199,118,0.16)" },
        { amp: 28, freq: 1.9, speed: -0.7, base: 0.68, color: "#155238", glow: "rgba(140,240,176,0.20)" },
        { amp: 22, freq: 2.3, speed: 1.15, base: 0.80, color: "#1f6b4a", glow: "rgba(49,199,118,0.24)" },
      ];

      for (let i = 0; i < layers.length; i++) {
        const l = layers[i];
        const yBase = height * l.base;

        ctx.beginPath();
        ctx.moveTo(0, height);
        const step = Math.max(16, width / 28);
        for (let x = 0; x <= width + step; x += step) {
          const nx = x / width;
          const y =
            yBase +
            Math.sin(nx * Math.PI * l.freq + t * l.speed * 3 + i * 1.4) * l.amp +
            Math.cos(nx * Math.PI * (l.freq * 0.65) - t * l.speed * 2 + i) * (l.amp * 0.45);
          ctx.lineTo(x, y);
        }
        ctx.lineTo(width, height);
        ctx.closePath();

        const grad = ctx.createLinearGradient(0, yBase - l.amp * 2, 0, height);
        grad.addColorStop(0, l.glow);
        grad.addColorStop(0.28, l.color);
        grad.addColorStop(1, "#07140e");
        ctx.fillStyle = grad;
        ctx.fill();

        // Crisp subtle horizon highlight ridge
        ctx.strokeStyle = i === 1 ? waveColor : "rgba(140,240,176,0.22)";
        ctx.lineWidth = i === 1 ? 1.2 : 0.8;
        ctx.stroke();
      }
    };

    const tick = (now: number) => {
      if (!inView || !visible || mq.matches) {
        raf = 0;
        return;
      }
      draw(now);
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
  }, [horizonColor, waveColor]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className={`block h-full w-full ${className}`}
    />
  );
}
