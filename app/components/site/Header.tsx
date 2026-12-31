import Image from "next/image";

const NAV = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#concepts", label: "Concepts" },
  { href: "#use-cases", label: "Use cases" },
  { href: "#cli", label: "CLI" },
];

export default function Header() {
  return (
    <header className="absolute inset-x-0 top-0 z-30">
      <div className="mx-auto flex max-w-7xl items-center justify-between gap-6 px-5 py-5 sm:px-8 lg:px-12">
        <a
          href="#top"
          aria-label="Eden home"
          className="group inline-flex items-center gap-2.5 rounded-full focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
        >
          <Image
            src="/brand/eden-icon.svg"
            alt=""
            width={38}
            height={38}
            priority
            unoptimized
            className="transition-transform duration-500 group-hover:scale-105"
          />
          <span className="font-heading text-[2rem] font-semibold leading-none tracking-[-0.01em] text-paper">
            Eden
          </span>
        </a>

        <nav
          aria-label="Primary"
          className="hidden items-center gap-7 text-[13.5px] text-night-ink/65 md:flex"
        >
          {NAV.map((item) => (
            <a
              key={item.href}
              href={item.href}
              className="transition-colors hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <a
          href="https://github.com/cridiv/Eden"
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-10 items-center gap-1.5 rounded-full border border-white/15 bg-white/[0.03] px-4 py-2 text-[13px] font-medium text-paper transition hover:border-white/30 hover:bg-white/[0.07] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
        >
          GitHub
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
    </header>
  );
}
