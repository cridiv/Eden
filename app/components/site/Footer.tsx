import Image from "next/image";
import GradientWaves from "@/components/react-bits/GradientWaves";
import ShapeWaves from "@/components/react-bits/ShapeWaves";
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
      {
        href: "https://github.com/cridiv/Eden",
        label: "GitHub",
        external: true,
      },
    ],
  },
];

export default function Footer() {
  return (
    <footer className="w-full border-t border-line-dark bg-night-2 text-night-ink">
      <div className="w-full overflow-hidden">
        {/* Top CTA Card with GradientWaves */}
        <div className="relative overflow-hidden border-b border-line-dark bg-night-3 px-5 py-20 text-center sm:px-8 sm:py-24 lg:px-12">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0"
          >
            <GradientWaves horizonColor="#0b2317" waveColor="#31c776" />
          </div>

          <div className="relative z-10 mx-auto max-w-xl">
            <h2 className="font-heading text-[clamp(2.25rem,4.5vw,3.5rem)] font-medium leading-[1.04] tracking-[-0.02em] text-paper">
              Merge the whole machine.
            </h2>
            <p className="mt-4 text-[15.5px] leading-relaxed text-night-ink">
              Fork a running machine, let agents work in parallel, and verify
              the merged result.
            </p>
            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <ActionButton href="#install" variant="paper">
                Get started
                <svg
                  viewBox="0 0 16 16"
                  className="size-3.5"
                  fill="none"
                  aria-hidden="true"
                >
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
        <div className="mx-auto grid w-full max-w-7xl gap-10 px-5 py-14 sm:px-8 md:grid-cols-[1.2fr_1fr] md:items-start lg:px-12">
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

          <nav
            aria-label="Footer"
            className="grid grid-cols-2 gap-8 md:justify-self-end md:min-w-[260px]"
          >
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

        {/* Bottom Animated ShapeWaves Wordmark Art */}
        <div
          aria-hidden="true"
          className="relative h-36 w-full overflow-hidden bg-night sm:h-44 md:h-52"
        >
          <ShapeWaves />
        </div>
      </div>
    </footer>
  );
}
