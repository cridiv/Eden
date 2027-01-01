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
        <div className="grid gap-10 px-6 py-12 sm:px-10 md:grid-cols-[1.2fr_1fr] md:items-start">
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
            <p className="mt-6 font-mono text-xs text-night-muted">
              © 2027 Eden · Built with Virtax
            </p>
          </div>

          <nav aria-label="Footer" className="grid grid-cols-2 gap-8 md:justify-self-end md:min-w-[260px]">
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
        </div>

        {/* Bottom Inverted Geometric Shape-Grid Wordmark Art (matches React Bits footer) */}
        <div
          aria-hidden="true"
          className="relative h-36 w-full overflow-hidden bg-night sm:h-44 md:h-52"
        >
          <svg
            viewBox="0 0 1200 220"
            preserveAspectRatio="xMidYMax slice"
            className="h-full w-full"
          >
            <defs>
              {/* Outer dense geometric shape pattern */}
              <pattern
                id="eden-grid-outer"
                width="16"
                height="16"
                patternUnits="userSpaceOnUse"
              >
                <circle cx="4" cy="4" r="2.1" fill="#31c776" />
                <rect x="10" y="2" width="4" height="4" fill="#8cf0b0" />
                <path d="M4 10l2.2 3.8H1.8z" fill="#1f6b4a" />
                <circle cx="12" cy="12" r="2.1" fill="#d9a441" />
              </pattern>

              {/* Subtle dimmer inner shape pattern inside the letterforms */}
              <pattern
                id="eden-grid-inner"
                width="16"
                height="16"
                patternUnits="userSpaceOnUse"
              >
                <circle cx="4" cy="4" r="1.4" fill="#155238" />
                <rect x="10.5" y="2.5" width="3" height="3" fill="#155238" />
                <path d="M4 10.5l1.8 3H2.2z" fill="#155238" />
                <circle cx="12" cy="12" r="1.4" fill="#155238" />
              </pattern>

              {/* Vertical fade so the grid emerges softly from the bottom up */}
              <linearGradient id="eden-art-fade" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0" stopColor="black" stopOpacity="0.15" />
                <stop offset="0.45" stopColor="white" stopOpacity="0.55" />
                <stop offset="1" stopColor="white" stopOpacity="1" />
              </linearGradient>

              {/* Inverted mask: white outer field, black cut-out wordmark */}
              <mask id="eden-wordmark-cutout">
                <rect width="1200" height="220" fill="url(#eden-art-fade)" />
                <text
                  x="600"
                  y="206"
                  textAnchor="middle"
                  fill="black"
                  fontFamily="var(--font-eleko), system-ui, sans-serif"
                  fontWeight="700"
                  fontSize="290"
                  letterSpacing="-8"
                >
                  Eden
                </text>
              </mask>

              {/* Normal mask for the subtle inner dimmer texture */}
              <mask id="eden-wordmark-inner">
                <rect width="1200" height="220" fill="black" />
                <text
                  x="600"
                  y="206"
                  textAnchor="middle"
                  fill="white"
                  fontFamily="var(--font-eleko), system-ui, sans-serif"
                  fontWeight="700"
                  fontSize="290"
                  letterSpacing="-8"
                >
                  Eden
                </text>
              </mask>
            </defs>

            {/* Outer dense geometric shape field with giant cropped Eden cut out */}
            <rect
              width="1200"
              height="220"
              fill="url(#eden-grid-outer)"
              mask="url(#eden-wordmark-cutout)"
            />

            {/* Subtle dimmer texture inside the Eden letterforms */}
            <rect
              width="1200"
              height="220"
              fill="url(#eden-grid-inner)"
              mask="url(#eden-wordmark-inner)"
            />
          </svg>
        </div>
      </div>
    </footer>
  );
}
