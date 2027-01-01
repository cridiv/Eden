const ROWS: Array<[string, string]> = [
  ["files", "src/checkout.js"],
  ["database", "004_retry.sql"],
  ["rows", "1 applied"],
  ["packages", "1 added"],
  ["tests", "passed"],
];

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
  return (
    <div className="w-full max-w-[540px] overflow-hidden rounded-3xl border border-line-dark bg-night-2">
      <div className="flex items-center gap-3 border-b border-line-dark px-5 py-3.5">
        <div className="flex shrink-0 items-center gap-1.5" aria-hidden="true">
          <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
          <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
          <span className="h-2.5 w-2.5 rounded-full bg-leaf-bright" />
        </div>
        <code className="min-w-0 truncate font-mono text-[11.5px] text-night-muted">
          eden merge agent-a agent-b --into main
        </code>
      </div>

      <div className="px-4 pt-6 pb-3 sm:px-6">
        <svg
          viewBox="0 0 460 220"
          className="w-full"
          role="img"
          aria-label="Two forks, agent-a and agent-b, branch from a shared base and merge into main."
        >
          <g fill="none" strokeWidth="2.5" strokeLinecap="round">
            <path
              className="graph-draw"
              pathLength={1}
              d="M70 110 C 122 110, 132 52, 200 52"
              stroke="#31C776"
              style={{ animationDelay: "0.1s" }}
            />
            <path
              className="graph-draw"
              pathLength={1}
              d="M70 110 C 122 110, 132 168, 200 168"
              stroke="#31C776"
              style={{ animationDelay: "0.2s" }}
            />
            <path
              className="graph-draw"
              pathLength={1}
              d="M216 52 C 295 52, 305 110, 384 110"
              stroke="#8CF0B0"
              style={{ animationDelay: "0.5s" }}
            />
            <path
              className="graph-draw"
              pathLength={1}
              d="M216 168 C 295 168, 305 110, 384 110"
              stroke="#D9A441"
              style={{ animationDelay: "0.6s" }}
            />
          </g>

          <g>
            <circle cx="64" cy="110" r="6" fill="#0E2E1D" stroke="#31C776" strokeWidth="2" />
            <circle cx="208" cy="52" r="6" fill="#31C776" stroke="#8CF0B0" strokeWidth="2" />
            <circle cx="208" cy="168" r="6" fill="#D9A441" stroke="#F0D9A8" strokeWidth="2" />
            <circle cx="392" cy="110" r="8" fill="#8CF0B0" stroke="#F7F3E8" strokeWidth="2" />
          </g>

          <g className="fill-night-muted font-mono" fontSize="11">
            <text x="64" y="138" textAnchor="middle">base</text>
            <text x="208" y="34" textAnchor="middle">agent-a</text>
            <text x="208" y="196" textAnchor="middle">agent-b</text>
            <text x="392" y="138" textAnchor="middle">main</text>
          </g>
        </svg>
      </div>

      <ul className="grid gap-2.5 border-t border-line-dark px-5 py-4 font-mono text-[12.5px]">
        {ROWS.map(([label, value]) => (
          <li key={label} className="flex items-center gap-3">
            <Check />
            <span className="w-[74px] shrink-0 text-night-muted">{label}</span>
            <span className="truncate text-night-ink">{value}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
