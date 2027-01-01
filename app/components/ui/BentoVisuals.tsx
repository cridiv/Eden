"use client";

export function ForkVisual() {
  return (
    <div
      aria-hidden="true"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <g className="fg-fork-top">
          <path
            d="M30 55 C 80 55, 100 38, 178 38"
            fill="none"
            stroke="#1f6b4a"
            strokeWidth="3"
            strokeLinecap="round"
          />
          <rect x="148" y="30" width="18" height="16" rx="4" fill="#1f6b4a" />
          <circle cx="178" cy="38" r="8" fill="#31c776" />
        </g>
        <g className="fg-fork-bottom">
          <path
            d="M30 55 C 80 55, 100 72, 178 72"
            fill="none"
            stroke="#d9a441"
            strokeWidth="3"
            strokeLinecap="round"
          />
          <rect x="148" y="64" width="18" height="16" rx="4" fill="#b8563a" />
          <circle cx="178" cy="72" r="8" fill="#d9a441" />
        </g>
        <circle cx="30" cy="55" r="8" fill="#10261a" />
      </svg>
    </div>
  );
}

export function CommitVisual() {
  return (
    <div
      aria-hidden="true"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <rect x="52" y="20" width="116" height="70" rx="14" fill="#fcf9f0" stroke="#e0dac8" strokeWidth="2" />
        <rect x="68" y="36" width="52" height="8" rx="4" fill="#10261a" />
        <rect x="68" y="52" width="76" height="6" rx="3" fill="#4a5f51" />
        <rect x="68" y="66" width="44" height="6" rx="3" fill="#4a5f51" />
        <circle cx="154" cy="34" r="14" fill="#1f6b4a" className="fg-seal" />
        <path
          d="M148 34l4 4 8-8"
          fill="none"
          stroke="#f7f3e8"
          strokeWidth="2.4"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="fg-seal-check"
        />
      </svg>
    </div>
  );
}

export function MergeVisual() {
  return (
    <div
      aria-hidden="true"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <g fill="none" stroke="#e0dac8" strokeWidth="3" strokeLinecap="round">
          <path d="M42 26 C 102 26, 120 55, 178 55" />
          <path d="M42 84 C 102 84, 120 55, 178 55" />
        </g>
        <g fill="none" strokeWidth="3" strokeLinecap="round">
          <path className="fg-merge-flow" pathLength={1} d="M42 26 C 102 26, 120 55, 178 55" stroke="#1f6b4a" />
          <path className="fg-merge-flow" pathLength={1} d="M42 84 C 102 84, 120 55, 178 55" stroke="#d9a441" style={{ animationDelay: "0.18s" }} />
        </g>
        <circle cx="42" cy="26" r="8" fill="#31c776" />
        <circle cx="42" cy="84" r="8" fill="#d9a441" />
        <g className="graph-node-merge">
          <circle cx="178" cy="55" r="14" fill="#1f6b4a" />
          <path
            d="M172 55l4 4 8-8"
            fill="none"
            stroke="#f7f3e8"
            strokeWidth="2.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>
      </svg>
    </div>
  );
}

export function ConflictVisual() {
  return (
    <div
      aria-hidden="true"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <path
          d="M32 28 L188 82"
          fill="none"
          stroke="#b8563a"
          strokeWidth="3"
          strokeLinecap="round"
        />
        <path
          d="M32 82 L188 28"
          fill="none"
          stroke="#d9a441"
          strokeWidth="3"
          strokeLinecap="round"
        />
        <circle cx="110" cy="55" r="13" fill="#b8563a" className="fg-conflict-knot" />
        <path
          d="M106 51l8 8M114 51l-8 8"
          fill="none"
          stroke="#f7f3e8"
          strokeWidth="2.2"
          strokeLinecap="round"
        />
      </svg>
    </div>
  );
}
