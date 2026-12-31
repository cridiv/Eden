const MAPPING: Array<[string, string]> = [
  ["commit", "A recorded step: who, why, and what changed"],
  ["branch", "fork — a live machine started from a point"],
  ["merge", "applies recorded changes to a new fork"],
  ["diff / log", "files, packages, database, services"],
  ["checkout", "checkpoint — a commit paired with a Virtax point"],
  ["conflict", "reported as a knot, never silently guessed"],
];

export default function GitInspired() {
  return (
    <section
      id="architecture"
      className="relative overflow-hidden bg-night text-night-ink"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            "radial-gradient(90% 70% at 80% 0%, rgba(31,107,74,0.35), transparent 60%), radial-gradient(70% 60% at 10% 100%, rgba(200,246,90,0.08), transparent 65%)",
        }}
      />

      <div className="relative mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.85fr)] lg:items-end lg:gap-16">
          <h2 className="reveal font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-paper">
            Git-inspired, <span className="text-leaf-glow">machine-native.</span>
          </h2>
          <p className="reveal max-w-md text-[1.06rem] leading-relaxed text-night-muted lg:justify-self-end">
            If you know commit, log, diff and merge, you already know Eden. The difference is
            that the repository is a running machine.
          </p>
        </div>

        <div className="mt-14 grid gap-12 lg:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)] lg:gap-16">
          {/* mapping table */}
          <div className="reveal">
            <div className="grid grid-cols-[110px_1fr] gap-x-4 border-b border-white/10 pb-3 font-mono text-[10px] uppercase tracking-[0.18em] text-night-muted/60">
              <span>Git</span>
              <span>Eden</span>
            </div>
            <dl className="divide-y divide-white/[0.07]">
              {MAPPING.map(([git, eden]) => (
                <div key={git} className="grid grid-cols-[110px_1fr] items-baseline gap-x-4 py-3.5">
                  <dt className="font-mono text-[13px] text-leaf-bright/90">{git}</dt>
                  <dd className="text-[15px] leading-snug text-night-ink/85">{eden}</dd>
                </div>
              ))}
            </dl>

            <p className="mt-8 max-w-lg rounded-2xl border border-white/10 bg-white/[0.03] p-5 font-mono text-[12px] leading-relaxed text-night-muted">
              <span className="text-leaf-bright">$</span> eden status agent-a
              <br />
              <span className="text-leaf-bright">$</span> eden diff agent-a agent-b --stat
              <br />
              <span className="text-leaf-bright">$</span> eden merge agent-a agent-b --into main --dry-run
            </p>
          </div>

          {/* architecture diagram */}
          <div className="reveal">
            <div className="overflow-hidden rounded-[26px] border border-white/10 bg-night-2/70 p-5 backdrop-blur-xl sm:p-7">
              <div className="mb-4 flex items-center justify-between">
                <span className="font-mono text-[10px] uppercase tracking-[0.18em] text-night-muted/60">
                  architecture
                </span>
                <span className="rounded-full border border-white/10 px-2.5 py-1 font-mono text-[10px] text-night-muted">
                  one worker · one fixed address
                </span>
              </div>

              <svg
                viewBox="0 0 520 400"
                className="w-full"
                role="img"
                aria-label="The eden CLI talks to the Virtax control API, which forks machines and runs virtax-sessiond in each fork. Each fork talks to a host-side history service."
              >
                <defs>
                  <linearGradient id="arch-line" x1="0" y1="0" x2="520" y2="400" gradientUnits="userSpaceOnUse">
                    <stop offset="0" stopColor="#31C776" />
                    <stop offset="1" stopColor="#C8F65A" />
                  </linearGradient>
                </defs>

                {/* boxes */}
                <g fontFamily="var(--font-geist-mono), monospace">
                  <rect x="18" y="34" width="130" height="64" rx="14" fill="#0C1D15" stroke="#2C5B41" strokeWidth="1.2" />
                  <text x="34" y="62" fontSize="13" fill="#E8F1E4">eden CLI</text>
                  <text x="34" y="80" fontSize="10" fill="#9DB8A8">status · diff · merge</text>

                  <rect x="192" y="34" width="130" height="64" rx="14" fill="#0C1D15" stroke="#2C5B41" strokeWidth="1.2" />
                  <text x="208" y="62" fontSize="13" fill="#E8F1E4">Virtax</text>
                  <text x="208" y="80" fontSize="10" fill="#9DB8A8">control API</text>

                  <rect x="372" y="8" width="130" height="76" rx="14" fill="#0C1D15" stroke="#2C5B41" strokeWidth="1.2" />
                  <text x="388" y="36" fontSize="13" fill="#E8F1E4">fork A</text>
                  <text x="388" y="54" fontSize="10" fill="#9DB8A8">app +</text>
                  <text x="388" y="68" fontSize="10" fill="#8CF0B0">virtax-sessiond</text>

                  <rect x="372" y="122" width="130" height="76" rx="14" fill="#0C1D15" stroke="#2C5B41" strokeWidth="1.2" />
                  <text x="388" y="150" fontSize="13" fill="#E8F1E4">fork B</text>
                  <text x="388" y="168" fontSize="10" fill="#9DB8A8">app +</text>
                  <text x="388" y="182" fontSize="10" fill="#8CF0B0">virtax-sessiond</text>

                  <rect x="120" y="304" width="382" height="72" rx="16" fill="#0C1D15" stroke="#2C5B41" strokeWidth="1.2" />
                  <text x="140" y="334" fontSize="13" fill="#E8F1E4">history service</text>
                  <text x="140" y="354" fontSize="10" fill="#9DB8A8">commits · blobs · lineage · merge planner</text>
                  <text x="482" y="334" textAnchor="end" fontSize="10" fill="#C8F65A">host service</text>
                </g>

                {/* edges */}
                <g fill="none" strokeLinecap="round">
                  <path d="M148 66 H192" stroke="url(#arch-line)" strokeWidth="1.8" />
                  <path className="graph-flow" d="M148 66 H192" stroke="#E8F1E4" strokeWidth="1.4" opacity="0.6" />
                  <path d="M322 58 C 348 58 348 46 372 46" stroke="url(#arch-line)" strokeWidth="1.8" />
                  <path d="M322 76 C 348 76 348 160 372 160" stroke="url(#arch-line)" strokeWidth="1.8" />
                  <path d="M418 84 C 418 130 340 140 340 304" stroke="url(#arch-line)" strokeWidth="1.8" />
                  <path d="M470 198 V304" stroke="url(#arch-line)" strokeWidth="1.8" />
                  <path className="graph-flow" d="M418 84 C 418 130 340 140 340 304" stroke="#E8F1E4" strokeWidth="1.4" opacity="0.5" />
                  <path className="graph-flow" d="M470 198 V304" stroke="#E8F1E4" strokeWidth="1.4" opacity="0.5" style={{ animationDelay: "0.7s" }} />
                </g>

                {/* captions */}
                <g fontFamily="var(--font-geist-mono), monospace" fontSize="9.5" fill="#9DB8A8">
                  <text x="170" y="56" textAnchor="middle">control</text>
                  <text x="340" y="130" fill="#9DB8A8">capture / fork</text>
                  <text x="482" y="262" textAnchor="end">HTTP · whoIs</text>
                </g>
              </svg>

              <p className="mt-4 border-t border-white/[0.07] pt-4 text-sm leading-relaxed text-night-muted">
                Machines reach history at one fixed address, even with egress off. Callers are
                identified by source address, so a fork cannot reuse its parent&apos;s identity.
              </p>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
