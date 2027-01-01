import Image from "next/image";
import ActionButton from "@/components/ui/ActionButton";

const COLUMNS = [
  {
    title: "Explore",
    links: [
      { href: "#how-it-works", label: "How it works" },
      { href: "#concepts", label: "Concepts" },
      { href: "#architecture", label: "Architecture" },
      { href: "#use-cases", label: "Use cases" },
    ],
  },
  {
    title: "Project",
    links: [
      { href: "#cli", label: "CLI" },
      { href: "#install", label: "Install" },
      { href: "https://github.com/cridiv/Eden", label: "GitHub", external: true },
    ],
  },
];

export default function Footer() {
  return (
    <footer className="bg-night px-4 pt-16 pb-10 text-night-ink sm:px-6 lg:px-10">
      <div className="mx-auto w-full max-w-6xl overflow-hidden rounded-[2rem] border border-line-dark bg-night-2">
        {/* Top CTA Card */}
        <div className="relative overflow-hidden border-b border-line-dark bg-night-3 px-6 py-16 text-center sm:px-10 sm:py-20">
          {/* Subtle solid-color geometric wave pattern */}
          <svg
            aria-hidden="true"
            viewBox="0 0 1200 240"
            preserveAspectRatio="none"
            className="pointer-events-none absolute inset-x-0 bottom-0 h-32 w-full"
          >
            <path
              d="M0 160 C 200 90, 400 210, 600 140 C 800 70, 1000 190, 1200 120 L 1200 240 L 0 240 Z"
              fill="#155238"
            />
            <path
              d="M0 188 C 240 125, 480 225, 720 162 C 960 98, 1080 195, 1200 148 L 1200 240 L 0 240 Z"
              fill="#1f6b4a"
            />
            <path
              d="M0 212 C 300 175, 560 232, 860 192 C 1030 170, 1120 205, 1200 188 L 1200 240 L 0 240 Z"
              fill="#0b2317"
            />
          </svg>

          <div className="relative z-10 mx-auto max-w-xl">
            <h2 className="font-heading text-[clamp(2.25rem,4.5vw,3.5rem)] font-medium leading-[1.04] tracking-[-0.02em] text-paper">
              Merge the whole machine.
            </h2>
            <p className="mt-4 text-[15.5px] leading-relaxed text-night-ink">
              Fork a running machine, let agents work in parallel, and verify the merged result.
            </p>
            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <ActionButton href="#install" variant="paper">
                Get started
                <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
                  <path
                    d="M3 8h10M9 4l4 4-4 4"
                    stroke="currentColor"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </ActionButton>
              <ActionButton
                href="https://github.com/cridiv/Eden"
                target="_blank"
                rel="noopener noreferrer"
                variant="dark"
              >
                View on GitHub
              </ActionButton>
            </div>
          </div>
        </div>

        {/* Middle Brand & Navigation Row */}
        <div className="grid gap-10 px-6 py-12 sm:px-10 md:grid-cols-[1.2fr_1fr_auto] md:items-start">
          <div>
            <a
              href="#top"
              aria-label="Eden home"
              className="inline-flex items-center gap-2.5 rounded-full focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
            >
              <Image
                src="/brand/eden-hex-merge-dark.svg"
                alt=""
                width={32}
                height={32}
                unoptimized
                className="h-8 w-8 rounded-lg object-contain"
              />
              <span className="font-heading text-[1.75rem] font-semibold leading-none tracking-[-0.01em] text-paper">
                Eden
              </span>
            </a>
            <p className="mt-4 max-w-xs text-sm leading-relaxed text-night-muted">
              Pull requests for running machines.
            </p>
          </div>

          <nav aria-label="Footer" className="grid grid-cols-2 gap-8">
            {COLUMNS.map((col) => (
              <div key={col.title} className="flex flex-col gap-2.5">
                <span className="font-mono text-[11px] uppercase tracking-[0.14em] text-night-muted">
                  {col.title}
                </span>
                {col.links.map((link) => (
                  <a
                    key={link.href}
                    href={link.href}
                    target={link.external ? "_blank" : undefined}
                    rel={link.external ? "noopener noreferrer" : undefined}
                    className="w-fit text-sm text-night-ink transition-colors hover:text-leaf-glow focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
                  >
                    {link.label}
                  </a>
                ))}
              </div>
            ))}
          </nav>

          <div className="flex flex-col gap-1.5 text-sm text-night-muted md:items-end">
            <span>© 2027 Eden</span>
          </div>
        </div>

        {/* Bottom Giant Geometric Shape-Masked Wordmark Art (React Bits style) */}
        <div
          aria-hidden="true"
          className="relative h-32 w-full overflow-hidden border-t border-line-dark bg-night sm:h-40 md:h-48"
        >
          <svg
            viewBox="0 0 1200 260"
            preserveAspectRatio="xMidYMax slice"
            className="h-full w-full"
          >
            <defs>
              <pattern
                id="eden-footer-shapes"
                width="32"
                height="32"
                patternUnits="userSpaceOnUse"
              >
                <circle cx="5" cy="5" r="2.8" fill="#31c776" />
                <rect x="13" y="2" width="5" height="5" fill="#1f6b4a" />
                <path d="M25 2l3.2 5.4h-6.4z" fill="#8cf0b0" />
                <path d="M5 13l3.2 5.4H1.8z" fill="#d9a441" />
                <circle cx="15.5" cy="15.5" r="2.8" fill="#8cf0b0" />
                <rect x="23" y="13" width="5" height="5" fill="#31c776" />
                <rect x="2.5" y="23" width="5" height="5" fill="#1f6b4a" />
                <path d="M15.5 23l3.2 5.4h-6.4z" fill="#31c776" />
                <circle cx="25.5" cy="25.5" r="2.8" fill="#d9a441" />
              </pattern>
              <mask id="eden-footer-mask">
                <rect width="1200" height="260" fill="black" />
                <text
                  x="600"
                  y="246"
                  textAnchor="middle"
                  fill="white"
                  fontFamily="var(--font-eleko), system-ui, sans-serif"
                  fontWeight="700"
                  fontSize="310"
                  letterSpacing="-6"
                >
                  Eden
                </text>
              </mask>
            </defs>
            <rect width="1200" height="260" fill="#0b2317" mask="url(#eden-footer-mask)" />
            <rect
              width="1200"
              height="260"
              fill="url(#eden-footer-shapes)"
              mask="url(#eden-footer-mask)"
            />
          </svg>
        </div>
      </div>
    </footer>
  );
}
