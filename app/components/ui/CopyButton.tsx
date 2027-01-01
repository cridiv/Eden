"use client";

import { useEffect, useRef, useState } from "react";

type CopyButtonProps = {
  text: string;
  className?: string;
  variant?: "dark" | "light";
};

export default function CopyButton({ text, className = "", variant = "dark" }: CopyButtonProps) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current);
    },
    [],
  );

  const onCopy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      if (timer.current) window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Clipboard is unavailable (insecure context or denied permission).
    }
  };

  const palette =
    variant === "light"
      ? "bg-ink text-paper hover:bg-forest focus-visible:outline-forest"
      : "bg-paper text-night hover:bg-leaf-glow focus-visible:outline-leaf-bright";

  return (
    <button
      type="button"
      onClick={onCopy}
      aria-label={copied ? "Copied to clipboard" : "Copy commands"}
      className={`inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-full px-4 py-2 font-mono text-[11.5px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 ${palette} ${className}`}
    >
      {copied ? (
        <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
          <path
            d="M3.4 8.4l2.9 2.9 6.3-6.9"
            stroke="currentColor"
            strokeWidth="1.7"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      ) : (
        <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
          <rect x="5.2" y="5.2" width="7.3" height="7.3" rx="1.6" stroke="currentColor" strokeWidth="1.4" />
          <path
            d="M10.8 3.6H4.9c-.9 0-1.6.7-1.6 1.6v5.9"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
        </svg>
      )}
      <span aria-live="polite">{copied ? "Copied" : "Copy"}</span>
    </button>
  );
}
