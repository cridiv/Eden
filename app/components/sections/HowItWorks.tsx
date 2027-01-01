const STEPS = [
  {
    title: "Checkpoint",
    body: "Capture the running machine as a Virtax point and record it as the base commit.",
  },
  {
    title: "Fork",
    body: "Start two or more machines from the same point, each with its own session identity.",
  },
  {
    title: "Work",
    body: "Agents or people edit files, install packages, migrate the database, add services.",
  },
  {
    title: "Commit",
    body: "Eden hashes tracked files, diffs packages and schema, captures row changes and seals the checkpoint.",
  },
  {
    title: "Plan",
    body: "Three-way compare against the shared base. Conflicts are listed before anything changes.",
  },
  {
    title: "Apply",
    body: "Fork the base, apply recorded changes, run migrations in order, restart affected services.",
  },
  {
    title: "Verify",
    body: "Run the merged manifest's tests. Success seals a new checkpoint; failure keeps the fork.",
  },
];

export default function HowItWorks() {
  return (
    <section id="how-it-works" className="bg-surface text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid gap-14 lg:grid-cols-[minmax(0,0.75fr)_minmax(0,1.25fr)] lg:gap-20">
          <div className="reveal lg:sticky lg:top-28 lg:self-start">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              From fork to verified merge.
            </h2>
            <p className="mt-5 max-w-sm text-[1.06rem] leading-relaxed text-ink-muted">
              Seven steps. The machine comes along for the ride — files, database and services
              included.
            </p>
          </div>

          <ol className="divide-y divide-line-light border-y border-line-light">
            {STEPS.map((step, index) => (
              <li
                key={step.title}
                className="reveal grid grid-cols-[2.5rem_1fr] items-baseline gap-4 py-6 sm:grid-cols-[3.5rem_10rem_1fr]"
              >
                <span className="font-mono text-sm text-forest">0{index + 1}</span>
                <h3 className="text-lg font-semibold text-ink">{step.title}</h3>
                <p className="col-start-2 text-[15px] leading-relaxed text-ink-muted sm:col-start-3">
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
