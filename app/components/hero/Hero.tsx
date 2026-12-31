import fs from "node:fs";
import path from "node:path";
import Header from "@/components/site/Header";
import HeroArt from "@/components/hero/HeroArt";
import HeroGraph from "@/components/hero/HeroGraph";
import SplitText from "@/components/react-bits/SplitText";
import CopyButton from "@/components/ui/CopyButton";

const HERO_IMAGE_CANDIDATES = [
  "images/hero-bg.webp",
  "images/hero-bg.avif",
  "images/hero-bg.jpeg",
  "images/hero-bg.jpg",
  "images/hero-bg.png",
  "art/hero-garden.webp",
  "art/hero-garden.avif",
  "art/hero-garden.jpg",
  "art/hero-garden.jpeg",
  "art/hero-garden.png",
];

function findHeroImage(): string | null {
  for (const relative of HERO_IMAGE_CANDIDATES) {
    try {
      if (fs.existsSync(path.join(process.cwd(), "public", relative))) return `/${relative}`;
    } catch {
      // ignore unreadable directories
    }
  }
  return null;
}

const INSTALL = "git clone https://github.com/cridiv/Eden\ncd Eden && sh platform/scripts/build.sh";

export default function Hero() {
  const heroImage = findHeroImage();

  return (
    <section
      id="top"
      className="relative isolate flex min-h-[100svh] flex-col overflow-hidden bg-night text-night-ink"
    >
      <HeroArt heroImage={heroImage} />
      <Header />

      <div className="relative z-10 mx-auto flex w-full max-w-7xl flex-1 flex-col justify-center px-5 pt-32 pb-28 sm:px-8 sm:pt-36 lg:px-12 lg:pt-40">
        <div className="grid items-center gap-12 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,0.8fr)] lg:gap-16">
          <div>
            <div style={{ fontSize: "clamp(3rem, 5.2vw, 4.75rem)" }}>
              <SplitText
                text="Pull requests for running machines."
                tag="h1"
                splitType="words"
                effect="rise"
                mask
                trigger="load"
                delay={70}
                duration={1.05}
                staggerFrom="start"
                textAlign="left"
                className="text-balance font-heading font-medium leading-[0.98] tracking-[-0.02em] text-paper [text-shadow:0_2px_44px_rgba(0,0,0,0.4)]"
              />
            </div>

            <p className="hero-fade hero-fade-1 mt-7 max-w-xl text-base leading-relaxed text-night-ink/80 sm:text-[1.075rem]">
              Fork a running machine, let agents or people work in each fork, then merge the
              code, database rows, packages and services — and verify the result with tests.
            </p>

            <div className="hero-fade hero-fade-2 mt-9 flex flex-wrap items-center gap-3">
              <a
                href="#how-it-works"
                className="group inline-flex min-h-11 items-center gap-2 rounded-full bg-paper px-6 py-3 text-sm font-medium text-night transition-colors hover:bg-leaf-glow focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
              >
                See how it works
                <svg
                  viewBox="0 0 16 16"
                  className="size-3.5 transition-transform duration-300 group-hover:translate-y-0.5"
                  fill="none"
                  aria-hidden="true"
                >
                  <path
                    d="M8 3v10M4 9l4 4 4-4"
                    stroke="currentColor"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </a>
              <a
                href="https://github.com/cridiv/Eden"
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-11 items-center gap-2 rounded-full border border-white/15 px-6 py-3 text-sm font-medium text-paper transition hover:border-white/30 hover:bg-white/[0.05] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
              >
                View on GitHub
                <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
                  <path
                    d="M4.5 11.5l7-7M6 4.5h5.5V10"
                    stroke="currentColor"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </a>
            </div>

            <div className="hero-fade hero-fade-3 mt-8 flex w-full max-w-xl flex-col gap-3 rounded-2xl border border-white/10 bg-night/45 p-4 backdrop-blur-md sm:flex-row sm:items-center sm:justify-between sm:gap-5">
              <div className="min-w-0 font-mono text-[11.5px] leading-relaxed text-night-ink/85 sm:text-[12px]">
                <div className="break-all">
                  <span className="mr-2 select-none text-leaf-bright">$</span>
                  git clone https://github.com/cridiv/Eden
                </div>
                <div className="mt-1 break-all">
                  <span className="mr-2 select-none text-leaf-bright">$</span>
                  cd Eden &amp;&amp; sh platform/scripts/build.sh
                </div>
              </div>
              <CopyButton text={INSTALL} className="self-start sm:self-center" />
            </div>
          </div>

          <div className="hero-card-rise flex justify-center lg:justify-end">
            <HeroGraph />
          </div>
        </div>
      </div>

      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 bottom-6 z-10 flex justify-center"
      >
        <div className="flex flex-col items-center gap-2 text-[10px] uppercase tracking-[0.24em] text-night-muted/60">
          <span>Scroll</span>
          <span className="scroll-cue h-8 w-px bg-gradient-to-b from-night-muted/70 to-transparent" />
        </div>
      </div>
    </section>
  );
}
