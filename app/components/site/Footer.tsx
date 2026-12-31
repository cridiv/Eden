import Image from "next/image";

const LINKS = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#concepts", label: "Concepts" },
  { href: "#architecture", label: "Architecture" },
  { href: "#use-cases", label: "Use cases" },
  { href: "#cli", label: "CLI" },
  { href: "#install", label: "Install" },
];

export default function Footer() {
  return (
    <footer className="bg-night text-night-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-14 sm:px-8 lg:px-12">
        <div className="flex flex-col gap-10 border-b border-white/10 pb-10 md:flex-row md:items-start md:justify-between">
          <div>
            <a
              href="#top"
              aria-label="Eden home"
              className="inline-flex items-center gap-2.5 rounded-full focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
            >
              <Image
                src="/brand/eden-icon.svg"
                alt=""
                width={40}
                height={40}
                unoptimized
              />
              <span className="font-heading text-[2rem] font-semibold leading-none tracking-[-0.01em] text-paper">
                Eden
              </span>
            </a>
            <p className="mt-4 max-w-sm text-sm leading-relaxed text-night-muted">
              Pull requests for running machines. Fork it, work it, merge what grew.
            </p>
          </div>

          <nav aria-label="Footer" className="flex flex-wrap gap-x-8 gap-y-3 text-sm text-night-muted">
            {LINKS.map((link) => (
              <a
                key={link.href}
                href={link.href}
                className="transition-colors hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
              >
                {link.label}
              </a>
            ))}
            <a
              href="https://github.com/cridiv/Eden"
              target="_blank"
              rel="noopener noreferrer"
              className="transition-colors hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
            >
              GitHub ↗
            </a>
          </nav>
        </div>

        <div className="mt-6 flex flex-col gap-2 text-xs text-night-muted/70 sm:flex-row sm:items-center sm:justify-between">
          <p>Built for the Virtax holiday hackathon · 2026</p>
          <p className="font-mono">Merges apply recorded changes. They never rerun commands.</p>
        </div>
      </div>
    </footer>
  );
}
