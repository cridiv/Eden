const MAPPING: Array<[string, string]> = [
  ["commit", "A recorded step: who, why, and what changed"],
  ["branch", "fork — a live machine started from a point"],
  ["merge", "Applies recorded changes to a new fork"],
  ["diff / log", "Files, packages, database, services"],
  ["checkout", "checkpoint — a commit paired with a Virtax point"],
  ["conflict", "Reported as a knot, never silently guessed"],
];

export default function GitInspired() {
  return (
    <section id="architecture" className="bg-night text-night-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)] lg:items-end lg:gap-16">
          <h2 className="reveal font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-paper">
            Git-inspired, <span className="text-leaf-glow">machine-native.</span>
          </h2>
          <p className="reveal max-w-md text-[1.06rem] leading-relaxed text-night-muted lg:justify-self-end">
            If you know commit, log, diff and merge, you already know Eden.
          </p>
        </div>

        <div className="mt-14 grid gap-12 lg:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)] lg:gap-16">
          <div className="reveal">
            <dl className="divide-y divide-line-dark border-y border-line-dark">
              {MAPPING.map(([git, eden]) => (
                <div key={git} className="grid grid-cols-[110px_1fr] items-baseline gap-x-4 py-4">
                  <dt className="font-mono text-[13px] text-leaf-bright">{git}</dt>
                  <dd className="text-[15px] leading-snug text-night-ink">{eden}</dd>
                </div>
              ))}
            </dl>
          </div>

          <div className="reveal">
            <div className="overflow-hidden rounded-3xl border border-line-dark bg-night-2 p-6 sm:p-8">
              <svg
                viewBox="0 0 520 340"
                className="w-full"
                role="img"
                aria-label="The eden CLI talks to the Virtax control API, which forks machines and runs virtax-sessiond in each fork. Each fork talks to a host-side history service."
              >
                {/* Base muted connections */}
                <g fill="none" strokeLinecap="round" strokeWidth="2" stroke="#1C3A2A">
                  <path d="M148 56 H192" />
                  <path d="M322 48 C 348 48 348 38 372 38" />
                  <path d="M322 66 C 348 66 348 148 372 148" />
                  <path d="M418 76 C 418 122 340 132 340 256" />
                  <path d="M470 186 V256" />
                </g>

                {/* Animated looping connections */}
                <g fill="none" strokeLinecap="round" strokeWidth="2.4">
                  <path className="arch-flow-1" pathLength={1} d="M148 56 H192" stroke="#31C776" />
                  <path className="arch-flow-2" pathLength={1} d="M322 48 C 348 48 348 38 372 38" stroke="#31C776" />
                  <path className="arch-flow-2" pathLength={1} d="M322 66 C 348 66 348 148 372 148" stroke="#D9A441" style={{ animationDelay: "0.15s" }} />
                  <path className="arch-flow-3" pathLength={1} d="M418 76 C 418 122 340 132 340 256" stroke="#8CF0B0" />
                  <path className="arch-flow-3" pathLength={1} d="M470 186 V256" stroke="#D9A441" style={{ animationDelay: "0.15s" }} />
                </g>

                <g fontFamily="var(--font-geist-mono), monospace">
                  <rect x="18" y="24" width="130" height="64" rx="16" fill="#07140E" stroke="#1C3A2A" strokeWidth="1.5" />
                  <text x="36" y="61" fontSize="13" fill="#E8F1E4">eden CLI</text>

                  <rect x="192" y="24" width="130" height="64" rx="16" fill="#07140E" stroke="#1C3A2A" strokeWidth="1.5" />
                  <text x="210" y="61" fontSize="13" fill="#E8F1E4">Virtax API</text>

                  <rect x="372" y="4" width="130" height="72" rx="16" fill="#07140E" stroke="#1C3A2A" strokeWidth="1.5" />
                  <text x="390" y="36" fontSize="13" fill="#E8F1E4">fork A</text>
                  <text x="390" y="56" fontSize="10" fill="#8CF0B0">virtax-sessiond</text>

                  <rect x="372" y="114" width="130" height="72" rx="16" fill="#07140E" stroke="#1C3A2A" strokeWidth="1.5" />
                  <text x="390" y="146" fontSize="13" fill="#E8F1E4">fork B</text>
                  <text x="390" y="166" fontSize="10" fill="#8CF0B0">virtax-sessiond</text>

                  <rect x="120" y="256" width="382" height="70" rx="16" fill="#07140E" stroke="#1C3A2A" strokeWidth="1.5" />
                  <text x="142" y="296" fontSize="13" fill="#E8F1E4">history service</text>
                  <text x="480" y="296" textAnchor="end" fontSize="10" fill="#9DB8A8">commits · blobs · lineage</text>
                </g>
              </svg>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
