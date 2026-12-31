"use client";

import Image from "next/image";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import LightRays from "@/components/react-bits/LightRays";

type HeroArtProps = {
  heroImage: string | null;
};

type Seed = {
  left: string;
  top: string;
  size: number;
  dur: string;
  delay: string;
  dx: string;
  dy: string;
  peak: number;
};

const SEEDS: Seed[] = [
  { left: "62%", top: "26%", size: 4, dur: "14s", delay: "-2s", dx: "18px", dy: "-46px", peak: 0.42 },
  { left: "74%", top: "58%", size: 3, dur: "17s", delay: "-6s", dx: "-14px", dy: "-38px", peak: 0.36 },
  { left: "86%", top: "34%", size: 5, dur: "19s", delay: "-9s", dx: "10px", dy: "-54px", peak: 0.4 },
  { left: "54%", top: "72%", size: 3, dur: "16s", delay: "-4s", dx: "20px", dy: "-30px", peak: 0.32 },
  { left: "92%", top: "70%", size: 4, dur: "21s", delay: "-12s", dx: "-18px", dy: "-42px", peak: 0.34 },
  { left: "68%", top: "14%", size: 3, dur: "15s", delay: "-7s", dx: "-8px", dy: "-32px", peak: 0.35 },
  { left: "41%", top: "18%", size: 3, dur: "18s", delay: "-5s", dx: "12px", dy: "-28px", peak: 0.26 },
  { left: "33%", top: "78%", size: 4, dur: "20s", delay: "-11s", dx: "16px", dy: "-36px", peak: 0.28 },
  { left: "80%", top: "84%", size: 3, dur: "13s", delay: "-1s", dx: "-10px", dy: "-30px", peak: 0.32 },
];

export default function HeroArt({ heroImage }: HeroArtProps) {
  const [motionOK, setMotionOK] = useState(false);
  const imageRef = useRef<HTMLDivElement>(null);
  const raysRef = useRef<HTMLDivElement>(null);
  const pollenRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setMotionOK(!mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  useEffect(() => {
    const image = imageRef.current;
    const rays = raysRef.current;
    const pollen = pollenRef.current;

    if (!motionOK) {
      if (image) image.style.transform = "";
      if (rays) rays.style.transform = "";
      if (pollen) pollen.style.transform = "";
      return;
    }

    let raf = 0;
    const apply = () => {
      raf = 0;
      const vh = Math.max(window.innerHeight, 1);
      const p = Math.min(window.scrollY / vh, 1);
      if (image) {
        image.style.transform = `translate3d(0, ${(p * 64).toFixed(1)}px, 0) scale(${(1.04 + p * 0.05).toFixed(3)})`;
      }
      if (rays) rays.style.transform = `translate3d(0, ${(p * 34).toFixed(1)}px, 0)`;
      if (pollen) pollen.style.transform = `translate3d(0, ${(p * 20).toFixed(1)}px, 0)`;
    };
    const onScroll = () => {
      if (!raf) raf = window.requestAnimationFrame(apply);
    };

    apply();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      window.removeEventListener("scroll", onScroll);
      if (raf) window.cancelAnimationFrame(raf);
    };
  }, [motionOK]);

  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
      {/* deep garden base */}
      <div
        className="absolute inset-0"
        style={{
          background:
            "radial-gradient(120% 100% at 78% 8%, #1c5b3c 0%, #0e2e1d 42%, #07140e 100%)",
        }}
      />

      {/* hero art (public/images/hero-bg.* or public/art/hero-garden.*) */}
      {heroImage ? (
        <div ref={imageRef} className="absolute inset-x-0 -top-[6%] h-[112%] will-change-transform">
          <Image
            src={heroImage}
            alt=""
            fill
            priority
            sizes="100vw"
            className="object-cover object-center opacity-90"
            style={{
              maskImage: "linear-gradient(to bottom, #000 58%, rgba(0,0,0,0.4) 88%, transparent 100%)",
              WebkitMaskImage: "linear-gradient(to bottom, #000 58%, rgba(0,0,0,0.4) 88%, transparent 100%)",
            }}
          />
        </div>
      ) : null}

      {/* volumetric sun rays (React Bits LightRays); static fallback for reduced motion */}
      <div ref={raysRef} className="absolute inset-0 will-change-transform">
        {motionOK ? (
          <LightRays
            raysOrigin="top-right"
            raysColor="#DFF6A6"
            raysSpeed={0.32}
            lightSpread={0.55}
            rayLength={2.8}
            rayDensity={0.85}
            tilt={8}
            raySharpness={0.38}
            glow={0.55}
            haze={0.38}
            atmosphere={0}
            intensity={1.08}
            saturation={0.65}
            noiseAmount={0.03}
            distortion={0.14}
            opacity={0.92}
            followMouse={false}
            cursorShadow={false}
            clickPulse={false}
            intro
          />
        ) : (
          <div
            className="absolute inset-0 mix-blend-screen"
            style={{
              background:
                "conic-gradient(from 200deg at 85% -10%, rgba(215,247,168,0.30), transparent 32%, transparent 68%, rgba(140,240,176,0.14))",
            }}
          />
        )}
      </div>

      {/* drifting pollen / fireflies */}
      <div ref={pollenRef} className="absolute inset-0 will-change-transform">
        {SEEDS.map((seed, index) => (
          <span
            key={index}
            className="pollen"
            style={
              {
                left: seed.left,
                top: seed.top,
                width: seed.size,
                height: seed.size,
                "--dur": seed.dur,
                "--delay": seed.delay,
                "--dx": seed.dx,
                "--dy": seed.dy,
                "--peak": seed.peak,
              } as CSSProperties
            }
          />
        ))}
      </div>

      {/* legibility shading: dark quiet area behind the copy, light stays at the right */}
      <div
        className="absolute inset-0"
        style={{
          background:
            "radial-gradient(ellipse 78% 88% at 24% 48%, rgba(7,20,14,0.76) 0%, rgba(7,20,14,0.44) 40%, rgba(7,20,14,0.12) 70%, transparent 86%)",
        }}
      />
      <div className="absolute inset-x-0 top-0 h-44 bg-gradient-to-b from-night/65 to-transparent" />
      <div className="absolute inset-x-0 bottom-0 h-40 bg-gradient-to-b from-transparent to-night" />
    </div>
  );
}
