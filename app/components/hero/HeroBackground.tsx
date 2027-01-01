"use client";

import { useEffect, useState } from "react";
import LightRays from "@/components/react-bits/LightRays";

export default function HeroBackground() {
  const [enabled, setEnabled] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setEnabled(!mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  if (!enabled) return null;

  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
      <LightRays
        raysOrigin="top-right"
        raysColor="#8cf0b0"
        raysSpeed={0.25}
        lightSpread={0.65}
        rayLength={2.4}
        rayDensity={0.7}
        tilt={6}
        raySharpness={0.35}
        glow={0.35}
        haze={0.2}
        atmosphere={0}
        intensity={0.75}
        saturation={0.6}
        noiseAmount={0}
        distortion={0}
        opacity={0.5}
        followMouse={false}
        cursorShadow={false}
        clickPulse={false}
        intro={false}
        maxDevicePixelRatio={0.75}
      />
    </div>
  );
}
