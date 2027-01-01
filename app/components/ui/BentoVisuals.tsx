"use client";

import { useState } from "react";

export function ForkVisual() {
  const [split, setSplit] = useState(true);

  return (
    <button
      type="button"
      onClick={() => setSplit((s) => !s)}
      aria-label="Toggle fork split animation"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4 press-sink"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <path
          d={split ? "M30 55 C 80 55, 100 24, 178 24" : "M30 55 C 80 55, 100 55, 178 55"}
          fill="none"
          stroke="#1f6b4a"
          strokeWidth="3"
          strokeLinecap="round"
          style={{ transition: "d 320ms ease" }}
        />
        <path
          d={split ? "M30 55 C 80 55, 100 86, 178 86" : "M30 55 C 80 55, 100 55, 178 55"}
          fill="none"
          stroke="#d9a441"
          strokeWidth="3"
          strokeLinecap="round"
          style={{ transition: "d 320ms ease" }}
        />
        <circle cx="30" cy="55" r="8" fill="#10261a" />
        <circle cx="178" cy={split ? 24 : 55} r="8" fill="#31c776" style={{ transition: "cy 320ms ease" }} />
        <circle cx="178" cy={split ? 86 : 55} r="8" fill="#d9a441" style={{ transition: "cy 320ms ease" }} />
        <rect x="148" y={split ? 16 : 47} width="18" height="16" rx="4" fill="#1f6b4a" style={{ transition: "y 320ms ease" }} />
        <rect x="148" y={split ? 78 : 47} width="18" height="16" rx="4" fill="#b8563a" style={{ transition: "y 320ms ease" }} />
      </svg>
    </button>
  );
}

export function CommitVisual() {
  const [sealed, setSealed] = useState(true);

  return (
    <button
      type="button"
      onClick={() => setSealed((s) => !s)}
      aria-label="Toggle commit seal animation"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4 press-sink"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <rect x="52" y="20" width="116" height="70" rx="14" fill="#fcf9f0" stroke="#e0dac8" strokeWidth="2" />
        <rect x="68" y="36" width="52" height="8" rx="4" fill="#10261a" />
        <rect x="68" y="52" width="76" height="6" rx="3" fill="#4a5f51" />
        <rect x="68" y="66" width="44" height="6" rx="3" fill="#4a5f51" />
        <circle
          cx="154"
          cy="34"
          r={sealed ? 15 : 11}
          fill={sealed ? "#1f6b4a" : "#d9a441"}
          style={{ transition: "all 240ms ease" }}
        />
        {sealed ? (
          <path d="M148 34l4 4 8-8" fill="none" stroke="#f7f3e8" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <circle cx="154" cy="34" r="3" fill="#f7f3e8" />
        )}
      </svg>
    </button>
  );
}

export function MergeVisual() {
  const [merged, setMerged] = useState(true);

  return (
    <button
      type="button"
      onClick={() => setMerged((s) => !s)}
      aria-label="Toggle merge animation"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4 press-sink"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <path
          d="M42 26 C 102 26, 120 55, 178 55"
          fill="none"
          stroke="#1f6b4a"
          strokeWidth="3"
          strokeLinecap="round"
        />
        <path
          d="M42 84 C 102 84, 120 55, 178 55"
          fill="none"
          stroke="#d9a441"
          strokeWidth="3"
          strokeLinecap="round"
        />
        <circle cx="42" cy="26" r="8" fill="#31c776" />
        <circle cx="42" cy="84" r="8" fill="#d9a441" />
        <circle
          cx="178"
          cy="55"
          r={merged ? 14 : 9}
          fill={merged ? "#1f6b4a" : "#10261a"}
          style={{ transition: "all 260ms ease" }}
        />
        <path
          d="M172 55l4 4 8-8"
          fill="none"
          stroke="#f7f3e8"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
          style={{ opacity: merged ? 1 : 0, transition: "opacity 220ms ease" }}
        />
      </svg>
    </button>
  );
}

export function ConflictVisual() {
  const [resolved, setResolved] = useState(false);

  return (
    <button
      type="button"
      onClick={() => setResolved((s) => !s)}
      aria-label="Toggle conflict resolution"
      className="flex h-36 w-full items-center justify-center rounded-2xl border border-line-light bg-paper p-4 press-sink"
    >
      <svg viewBox="0 0 220 110" className="h-full w-full">
        <path
          d={resolved ? "M32 32 H188" : "M32 28 L188 82"}
          fill="none"
          stroke={resolved ? "#1f6b4a" : "#b8563a"}
          strokeWidth="3"
          strokeLinecap="round"
          style={{ transition: "all 260ms ease" }}
        />
        <path
          d={resolved ? "M32 78 H188" : "M32 82 L188 28"}
          fill="none"
          stroke={resolved ? "#31c776" : "#d9a441"}
          strokeWidth="3"
          strokeLinecap="round"
          style={{ transition: "all 260ms ease" }}
        />
        <circle
          cx="110"
          cy="55"
          r={resolved ? 8 : 13}
          fill={resolved ? "#1f6b4a" : "#b8563a"}
          style={{ transition: "all 240ms ease" }}
        />
        {resolved ? (
          <path d="M106 55l3 3 5-5" fill="none" stroke="#f7f3e8" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <path d="M106 51l8 8M114 51l-8 8" fill="none" stroke="#f7f3e8" strokeWidth="2.2" strokeLinecap="round" />
        )}
      </svg>
    </button>
  );
}
