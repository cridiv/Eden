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
      <div className="mx-auto flex w-full max-w-7xl flex-col gap-8 px-5 py-12 sm:px-8 md:flex-row md:items-center md:justify-between lg:px-12">
        <a
          href="#top"
          aria-label="Eden home"
          className="inline-flex w-fit items-center gap-2.5 rounded-full focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
        >
          <Image src="/brand/eden-icon.svg" alt="" width={32} height={32} unoptimized />
          <span className="font-heading text-[1.75rem] font-semibold leading-none tracking-[-0.01em] text-paper">
            Eden
          </span>
        </a>

        <nav aria-label="Footer" className="flex flex-wrap items-center gap-2 text-sm text-night-muted">
          {LINKS.map((link) => (
            <a
              key={link.href}
              href={link.href}
              className="rounded-full px-3 py-1.5 transition-colors hover:bg-night-2 hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
            >
              {link.label}
            </a>
          ))}
          <a
            href="https://github.com/cridiv/Eden"
            target="_blank"
            rel="noopener noreferrer"
            className="rounded-full bg-night-2 px-3.5 py-1.5 text-paper transition-colors hover:bg-night-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
          >
            GitHub ↗
          </a>
        </nav>
      </div>
    </footer>
  );
}
