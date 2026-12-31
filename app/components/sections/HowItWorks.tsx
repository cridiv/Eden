import Image from "next/image";

const STEPS = [
  {
    n: "01",
    title: "Checkpoint",
    body: "Capture the running machine as a Virtax point and record it as the base commit.",
  },
  {
    n: "02",
    title: "Fork",
    body: "Start two or more machines from the same point, each with its own session identity.",
  },
  {
    n: "03",
    title: "Work",
    body: "Agents or people edit files, install packages, migrate the database, add services.",
  },
  {
    n: "04",
    title: "Commit",
    body: "Eden hashes tracked files, diffs packages and schema, captures row changes and seals the checkpoint.",
  },
  {
    n: "05",
    title: "Plan",
    body: "Three-way compare against the shared base. Untracked work is flagged; conflicts are listed before anything changes.",
  },
  {
    n: "06",
    title: "Apply",
    body: "Fork the base, apply recorded changes, run migrations in order, restart affected services.",
  },
  {
    n: "07",
    title: "Verify",
    body: "Run the merged manifest's tests. Success seals a new checkpoint; failure keeps the fork for inspection.",
  },
];

export default function HowItWorks() {
  return (
    <section id="how-it-works" className="relative bg-surface text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)] lg:items-end lg:gap-16">
          <h2 className="reveal font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
            From fork to verified merge.
          </h2>
          <p className="reveal max-w-md text-[1.06rem] leading-relaxed text-ink-muted lg:justify-self-end">
            Seven steps, almost all familiar. The new part is that the machine comes along for
            the ride — files, database and services included.
          </p>
        </div>

        <div className="mt-14 grid gap-12 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] lg:gap-20">
          <div className="reveal lg:sticky lg:top-10 lg:self-start">
            <div className="relative aspect-[3/4] w-full overflow-hidden rounded-[2rem] bg-forest/10 shadow-[0_40px_80px_-40px_rgba(16,38,26,0.45)]">
              <Image
                src="/images/branching-tree.webp"
                alt="A tree whose branches split repeatedly, each bearing a different kind of fruit."
                fill
                sizes="(min-width: 1024px) 36vw, 92vw"
                className="object-cover"
              />
              <div className="absolute inset-x-4 bottom-4 rounded-2xl border border-white/10 bg-night/60 p-4 backdrop-blur-md">
                <p className="font-mono text-[11px] text-leaf-bright">base</p>
                <div className="mt-2 flex items-center gap-3 font-mono text-[12px] text-paper">
                  <span className="rounded-full border border-white/10 px-2.5 py-1">agent-a</span>
                  <svg viewBox="0 0 24 12" className="h-3 w-8 text-night-muted" fill="none" aria-hidden="true">
                    <path d="M2 6h20M16 2l6 4-6 4" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
                  </svg>
                  <span className="rounded-full border border-white/10 px-2.5 py-1">agent-b</span>
                </div>
              </div>
            </div>
          </div>

          <ol className="relative space-y-8 border-l border-ink/12 pl-8">
            {STEPS.map((step) => (
              <li key={step.n} className="reveal relative">
                <span
                  aria-hidden="true"
                  className="absolute -left-[41px] top-1.5 flex size-[18px] items-center justify-center rounded-full border-2 border-forest bg-surface"
                >
                  <span className="size-1.5 rounded-full bg-forest" />
                </span>
                <div className="flex items-baseline gap-3">
                  <span className="font-mono text-[11px] text-forest/70">{step.n}</span>
                  <h3 className="text-lg font-semibold text-ink">{step.title}</h3>
                </div>
                <p className="mt-1.5 max-w-xl text-[15px] leading-relaxed text-ink-muted">
                  {step.body}
                </p>
              </li>
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}
