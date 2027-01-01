import Image from "next/image";

const NAV = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#concepts", label: "Concepts" },
  { href: "#use-cases", label: "Use cases" },
  { href: "#cli", label: "CLI" },
];

export default function Header() {
  return (
    <header className="pointer-events-none fixed inset-x-0 top-5 z-50 flex justify-center px-4">
      <div className="pointer-events-auto flex items-center gap-2 rounded-full border border-line-dark bg-night-2 p-2 pl-4 sm:gap-6">
        <a
          href="#top"
          aria-label="Eden home"
          className="inline-flex shrink-0 items-center gap-2 rounded-full pr-1 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
        >
          <Image
            src="/brand/eden-icon.svg"
            alt=""
            width={28}
            height={28}
            priority
            unoptimized
          />
          <span className="font-heading text-[1.5rem] font-semibold leading-none tracking-[-0.01em] text-paper">
            Eden
          </span>
        </a>

        <nav
          aria-label="Primary"
          className="hidden items-center gap-1 text-[13.5px] text-night-muted md:flex"
        >
          {NAV.map((item) => (
            <a
              key={item.href}
              href={item.href}
              className="rounded-full px-3.5 py-2 transition-colors hover:bg-night-3 hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <a
          href="https://github.com/cridiv/Eden"
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-full bg-paper px-5 py-2 text-[13px] font-medium text-night transition-colors hover:bg-leaf-glow focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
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
