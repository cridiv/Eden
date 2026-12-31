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
    <div className="relative w-full max-w-[540px]">
      {/* ambient glow */}
      <div
        aria-hidden="true"
        className="absolute -inset-10 -z-10 rounded-[48px] blur-2xl"
        style={{
          background:
            "radial-gradient(closest-side, rgba(49,199,118,0.22), rgba(217,164,65,0.08) 55%, transparent 78%)",
        }}
      />

      <div className="overflow-hidden rounded-[26px] border border-white/10 bg-night/55 shadow-[0_30px_90px_-30px_rgba(0,0,0,0.85)] backdrop-blur-xl">
        {/* window bar */}
        <div className="flex items-center gap-3 border-b border-white/[0.07] px-5 py-3.5">
          <div className="flex shrink-0 items-center gap-1.5" aria-hidden="true">
            <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
            <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
            <span className="h-2.5 w-2.5 rounded-full bg-leaf-bright/80" />
          </div>
          <code className="min-w-0 truncate font-mono text-[11px] text-night-muted">
            eden merge agent-a agent-b --into main
          </code>
        </div>

        {/* branch graph */}
        <div className="px-4 pt-5 pb-3 sm:px-5">
          <svg
            viewBox="0 0 460 230"
            className="w-full"
            role="img"
            aria-label="Two forks, agent-a and agent-b, branch from a shared base and merge into main."
          >
            <defs>
              <linearGradient id="graph-green" x1="64" y1="115" x2="392" y2="115" gradientUnits="userSpaceOnUse">
                <stop offset="0" stopColor="#0A5234" />
                <stop offset="0.5" stopColor="#31C776" />
                <stop offset="1" stopColor="#8CF0B0" />
              </linearGradient>
              <linearGradient id="graph-gold" x1="64" y1="115" x2="392" y2="115" gradientUnits="userSpaceOnUse">
                <stop offset="0" stopColor="#0A5234" />
                <stop offset="0.55" stopColor="#D9A441" />
                <stop offset="1" stopColor="#F0D9A8" />
              </linearGradient>
              <filter id="soft-glow" x="-150%" y="-150%" width="400%" height="400%">
                <feGaussianBlur stdDeviation="6" />
              </filter>
            </defs>

            {/* glowing node halos */}
            <g filter="url(#soft-glow)">
              <circle className="graph-node-glow" cx="64" cy="115" r="14" fill="#31C776" />
              <circle className="graph-node-glow" cx="208" cy="56" r="14" fill="#31C776" style={{ animationDelay: "0.6s" }} />
              <circle className="graph-node-glow" cx="208" cy="174" r="14" fill="#D9A441" style={{ animationDelay: "1.1s" }} />
              <circle className="graph-node-glow" cx="392" cy="115" r="18" fill="#8CF0B0" style={{ animationDelay: "1.5s" }} />
            </g>

            {/* branch paths draw on */}
            <g fill="none" strokeWidth="2.6" strokeLinecap="round">
              <path
                className="graph-draw"
                pathLength={1}
                d="M70 115 C 122 115, 132 56, 200 56"
                stroke="url(#graph-green)"
                style={{ animationDelay: "0.15s" }}
              />
              <path
                className="graph-draw"
                pathLength={1}
                d="M70 115 C 122 115, 132 174, 200 174"
                stroke="url(#graph-green)"
                style={{ animationDelay: "0.3s" }}
              />
              <path
                className="graph-draw"
                pathLength={1}
                d="M216 56 C 295 56, 305 115, 384 115"
                stroke="url(#graph-green)"
                style={{ animationDelay: "0.85s" }}
              />
              <path
                className="graph-draw"
                pathLength={1}
                d="M216 174 C 295 174, 305 115, 384 115"
                stroke="url(#graph-gold)"
                style={{ animationDelay: "1s" }}
              />
            </g>

            {/* flowing energy dashes */}
            <g fill="none" strokeWidth="1.5" strokeLinecap="round" opacity="0.55">
              <path className="graph-flow" d="M70 115 C 122 115, 132 56, 200 56" stroke="#E8F1E4" />
              <path className="graph-flow" d="M70 115 C 122 115, 132 174, 200 174" stroke="#E8F1E4" style={{ animationDelay: "0.5s" }} />
              <path className="graph-flow" d="M216 56 C 295 56, 305 115, 384 115" stroke="#E8F1E4" style={{ animationDelay: "1s" }} />
              <path className="graph-flow" d="M216 174 C 295 174, 305 115, 384 115" stroke="#F0D9A8" style={{ animationDelay: "1.4s" }} />
            </g>

            {/* nodes */}
            <g>
              <circle cx="64" cy="115" r="6" fill="#0E5E3D" stroke="#31C776" strokeWidth="1.6" />
              <circle cx="208" cy="56" r="6" fill="#31C776" stroke="#8CF0B0" strokeWidth="1.6" />
              <circle cx="208" cy="174" r="6" fill="#D9A441" stroke="#F0D9A8" strokeWidth="1.6" />
              <circle cx="392" cy="115" r="8" fill="#8CF0B0" stroke="#F7F3E8" strokeWidth="1.8" />
            </g>

            {/* leaves on the commit nodes */}
            <g>
              <path
                className="graph-leaf"
                d="M0 0 C-2.4 -1.8 -2.8 -5.4 0 -8.5 C2.8 -5.4 2.4 -1.8 0 0 Z"
                fill="#8CF0B0"
                transform="translate(212 51) rotate(40)"
              />
              <path
                className="graph-leaf"
                d="M0 0 C-2.4 -1.8 -2.8 -5.4 0 -8.5 C2.8 -5.4 2.4 -1.8 0 0 Z"
                fill="#F0D9A8"
                transform="translate(212 179) rotate(140)"
                style={{ animationDelay: "0.5s" }}
              />
              <path
                className="graph-leaf"
                d="M0 0 C-2.4 -1.8 -2.8 -5.4 0 -8.5 C2.8 -5.4 2.4 -1.8 0 0 Z"
                fill="#E8F1E4"
                transform="translate(392 106)"
                style={{ animationDelay: "0.9s" }}
              />
            </g>

            {/* labels */}
            <g className="fill-night-muted font-mono" fontSize="11">
              <text x="64" y="143" textAnchor="middle">base</text>
              <text x="208" y="36" textAnchor="middle">agent-a</text>
              <text x="208" y="202" textAnchor="middle">agent-b</text>
              <text x="392" y="143" textAnchor="middle">main</text>
            </g>
          </svg>
        </div>

        {/* merge summary */}
        <ul className="grid gap-2 border-t border-white/[0.07] px-5 py-4 font-mono text-[12px] sm:text-[12.5px]">
          {ROWS.map(([label, value]) => (
            <li key={label} className="flex items-center gap-3">
              <Check />
              <span className="w-[70px] shrink-0 text-night-muted/60">{label}</span>
              <span className="truncate text-night-ink/90">{value}</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
