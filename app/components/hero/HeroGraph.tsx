"use client";

import { useState } from "react";

type NodeId = "base" | "agent-a" | "agent-b" | "main";

const NODE_DETAILS: Record<NodeId, Array<[string, string]>> = {
  base: [
    ["commit", "cp_base · sealed"],
    ["files", "src/checkout.js"],
    ["database", "003_orders.sql"],
    ["services", "web:3000 · db:5432"],
  ],
  "agent-a": [
    ["files", "src/checkout.js"],
    ["packages", "retry-queue@1.2"],
    ["services", "worker added"],
    ["tests", "4 passed"],
  ],
  "agent-b": [
    ["database", "004_retry.sql"],
    ["rows", "1 updated"],
    ["packages", "pg-pool@3.1"],
    ["tests", "3 passed"],
  ],
  main: [
    ["files", "src/checkout.js"],
    ["database", "004_retry.sql"],
    ["rows", "1 applied"],
    ["tests", "passed"],
  ],
};

function Check() {
  return (
    <svg viewBox="0 0 16 16" className="size-3.5 shrink-0 text-leaf-bright" fill="none" aria-hidden="true">
      <path
        d="M3.4 8.4l2.9 2.9 6.3-6.9"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export default function HeroGraph() {
  const [active, setActive] = useState<NodeId>("main");
  const rows = NODE_DETAILS[active];

  return (
    <div className="w-full max-w-[540px] overflow-hidden rounded-3xl border border-line-dark bg-night-2">
      <div className="flex items-center justify-between gap-3 border-b border-line-dark px-5 py-3">
        <div className="flex shrink-0 items-center gap-1.5" aria-hidden="true">
          <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
          <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
          <span className="h-2.5 w-2.5 rounded-full bg-leaf-bright" />
        </div>
        <div className="flex items-center gap-1">
          {(["base", "agent-a", "agent-b", "main"] as NodeId[]).map((id) => (
            <button
              key={id}
              type="button"
              onClick={() => setActive(id)}
              className={`rounded-full px-2.5 py-1 font-mono text-[10.5px] transition-colors press-sink ${
                active === id
                  ? "bg-forest text-paper"
                  : "bg-night text-night-muted hover:text-paper"
              }`}
            >
              {id}
            </button>
          ))}
        </div>
      </div>

      <div className="px-4 pt-6 pb-3 sm:px-6">
        <svg
          viewBox="0 0 460 220"
          className="w-full"
          role="img"
          aria-label="Interactive branch graph: click base, agent-a, agent-b, or main to inspect each machine state."
        >
          {/* Base muted track lines */}
          <g fill="none" stroke="#1C3A2A" strokeWidth="2.5" strokeLinecap="round">
            <path d="M70 110 C 122 110, 132 52, 200 52" />
            <path d="M70 110 C 122 110, 132 168, 200 168" />
            <path d="M216 52 C 295 52, 305 110, 384 110" />
            <path d="M216 168 C 295 168, 305 110, 384 110" />
          </g>

          {/* Looping animated lines: base -> forks -> main -> loop back */}
          <g fill="none" strokeWidth="2.8" strokeLinecap="round">
            <path
              className="graph-loop-1"
              pathLength={1}
              d="M70 110 C 122 110, 132 52, 200 52"
              stroke={active === "agent-b" ? "#1C3A2A" : "#31C776"}
            />
            <path
              className="graph-loop-1"
              pathLength={1}
              d="M70 110 C 122 110, 132 168, 200 168"
              stroke={active === "agent-a" ? "#1C3A2A" : "#D9A441"}
              style={{ animationDelay: "0.14s" }}
            />
            <path
              className="graph-loop-2"
              pathLength={1}
              d="M216 52 C 295 52, 305 110, 384 110"
              stroke={active === "agent-b" ? "#1C3A2A" : "#8CF0B0"}
            />
            <path
              className="graph-loop-2"
              pathLength={1}
              d="M216 168 C 295 168, 305 110, 384 110"
              stroke={active === "agent-a" ? "#1C3A2A" : "#D9A441"}
              style={{ animationDelay: "0.14s" }}
            />
          </g>

          <g className="cursor-pointer">
            <g onClick={() => setActive("base")}>
              <circle cx="64" cy="110" r={active === "base" ? 13 : 9} fill="#0E2E1D" stroke="#31C776" strokeWidth="2" style={{ transition: "r 180ms ease" }} />
              <circle cx="64" cy="110" r="4" fill="#8CF0B0" />
            </g>
            <g onClick={() => setActive("agent-a")}>
              <circle cx="208" cy="52" r={active === "agent-a" ? 13 : 9} fill="#155238" stroke="#8CF0B0" strokeWidth="2" style={{ transition: "r 180ms ease" }} />
              <circle cx="208" cy="52" r="4" fill="#31C776" />
            </g>
            <g onClick={() => setActive("agent-b")}>
              <circle cx="208" cy="168" r={active === "agent-b" ? 13 : 9} fill="#3B2E12" stroke="#F0D9A8" strokeWidth="2" style={{ transition: "r 180ms ease" }} />
              <circle cx="208" cy="168" r="4" fill="#D9A441" />
            </g>
            <g onClick={() => setActive("main")} className="graph-node-merge">
              <circle cx="392" cy="110" r={active === "main" ? 15 : 11} fill="#1F6B4A" stroke="#F7F3E8" strokeWidth="2" style={{ transition: "r 180ms ease" }} />
              <circle cx="392" cy="110" r="5" fill="#8CF0B0" />
            </g>
          </g>

          <g className="font-mono" fontSize="11">
            <text x="64" y="142" textAnchor="middle" fill={active === "base" ? "#F7F3E8" : "#9DB8A8"}>base</text>
            <text x="208" y="30" textAnchor="middle" fill={active === "agent-a" ? "#F7F3E8" : "#9DB8A8"}>agent-a</text>
            <text x="208" y="200" textAnchor="middle" fill={active === "agent-b" ? "#F7F3E8" : "#9DB8A8"}>agent-b</text>
            <text x="392" y="142" textAnchor="middle" fill={active === "main" ? "#F7F3E8" : "#9DB8A8"}>main</text>
          </g>
        </svg>
      </div>

      <ul className="grid gap-2.5 border-t border-line-dark px-5 py-4 font-mono text-[12.5px]">
        {rows.map(([label, value]) => (
          <li key={`${active}-${label}`} className="flex items-center gap-3">
            <Check />
            <span className="w-[78px] shrink-0 text-night-muted">{label}</span>
            <span className="truncate text-night-ink">{value}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
