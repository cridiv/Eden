"use client";

import Image from "next/image";
import { useEffect, useState } from "react";
import ActionButton from "@/components/ui/ActionButton";

const NAV = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#concepts", label: "Concepts" },
  { href: "#use-cases", label: "Use cases" },
  { href: "#cli", label: "CLI" },
];

export default function Header() {
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return (
    <header className="fixed top-0 inset-x-0 z-50 w-full bg-transparent">
      <div className="mx-auto flex flex-col items-center px-4 pt-[max(0.75rem,env(safe-area-inset-top))] pb-2 sm:px-6">
        <div className="relative grid h-14 w-full max-w-4xl grid-cols-[1fr_auto_1fr] items-center gap-2 rounded-full border border-line-dark bg-night-2 px-2 sm:gap-3 md:gap-4 md:px-4">
          {/* Left: mobile hamburger + desktop links */}
          <div className="flex items-center justify-self-start">
            <button
              type="button"
              onClick={() => setOpen((prev) => !prev)}
              aria-label={open ? "Close menu" : "Open menu"}
              aria-expanded={open}
              aria-controls="mobile-nav"
              className="flex h-10 w-10 items-center justify-center rounded-full text-night-ink transition-colors hover:bg-night-3 active:scale-95 md:hidden"
            >
              {open ? (
                <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M18 6L6 18M6 6l12 12" />
                </svg>
              ) : (
                <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M20 12L10 12" />
                  <path d="M20 5L4 5" />
                  <path d="M20 19L4 19" />
                </svg>
              )}
            </button>

            <nav aria-label="Primary" className="hidden items-center gap-0.5 md:flex">
              {NAV.map((item) => (
                <a
                  key={item.href}
                  href={item.href}
                  className="inline-flex h-9 items-center rounded-full px-3 text-[13.5px] font-medium whitespace-nowrap text-night-muted transition-colors hover:bg-night-3 hover:text-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
                >
                  {item.label}
                </a>
              ))}
            </nav>
          </div>

          {/* Center: Eden hex-merge logo + wordmark */}
          <a
            href="#top"
            aria-label="Eden home"
            onClick={() => setOpen(false)}
            className="flex shrink-0 items-center justify-self-center gap-2 rounded-full transition-[opacity,transform] duration-200 hover:opacity-85 active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
          >
            <Image
              src="/brand/eden-hex-merge-dark.svg"
              alt=""
              width={28}
              height={28}
              priority
              unoptimized
              className="h-7 w-7 rounded-lg object-contain"
            />
            <span className="font-heading text-[1.45rem] font-semibold leading-none tracking-[-0.01em] text-paper">
              Eden
            </span>
          </a>

          {/* Right: GitHub action pill */}
          <div className="flex shrink-0 items-center justify-self-end gap-2">
            <ActionButton
              href="https://github.com/cridiv/Eden"
              target="_blank"
              rel="noopener noreferrer"
              variant="action"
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
            </ActionButton>
          </div>
        </div>

        {/* Mobile menu panel */}
        {open ? (
          <nav
            id="mobile-nav"
            aria-label="Mobile"
            className="mt-2 grid w-full max-w-4xl gap-1 rounded-3xl border border-line-dark bg-night-2 p-2 md:hidden"
          >
            {NAV.map((item) => (
              <a
                key={item.href}
                href={item.href}
                onClick={() => setOpen(false)}
                className="flex h-11 items-center rounded-full px-4 text-[14px] font-medium text-night-ink transition-colors hover:bg-night-3 hover:text-paper"
              >
                {item.label}
              </a>
            ))}
          </nav>
        ) : null}
      </div>
    </header>
  );
}
