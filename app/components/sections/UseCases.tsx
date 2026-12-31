import { BranchIcon, FruitIcon, KnotIcon, RingsIcon } from "@/components/site/icons";

const CASES = [
  {
    icon: BranchIcon,
    title: "Parallel agents",
    body: "Give several agents the same starting point, let each one work in its own fork, and merge the best of what grew.",
  },
  {
    icon: RingsIcon,
    title: "Migration rehearsals",
    body: "Try a schema change in a fork, merge it with another fork's data, and let the tests decide whether it lands.",
  },
  {
    icon: FruitIcon,
    title: "Database experiments",
    body: "Row-level changes from Postgres logical decoding, compared by primary key before they reach the merged fork.",
  },
  {
    icon: KnotIcon,
    title: "Keep the failed fork",
    body: "A merge that fails apply or tests is left intact for inspection. The base and both forks stay untouched.",
  },
];

export default function UseCases() {
  return (
    <section id="use-cases" className="relative bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="grid gap-12 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] lg:gap-16">
          <div className="reveal lg:sticky lg:top-10 lg:self-start">
            <h2 className="font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              One garden, many ways to grow.
            </h2>
            <p className="mt-6 max-w-md text-[1.06rem] leading-relaxed text-ink-muted">
              Eden fits wherever forking a live machine is cheaper than rebuilding one from
              scratch — and wherever the database is part of the change.
            </p>
            <p className="mt-8 font-mono text-[11px] uppercase tracking-[0.18em] text-forest/70">
              fork · diff · plan · resolve · apply · verify
            </p>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            {CASES.map((item, index) => (
              <article
                key={item.title}
                className="reveal rounded-[1.5rem] border border-ink/10 bg-surface p-6 transition-colors hover:border-forest/30"
              >
                <div className="flex items-center justify-between">
                  <span className="flex size-10 items-center justify-center rounded-xl bg-forest/10 text-forest">
                    <item.icon className="size-5" />
                  </span>
                  <span className="font-mono text-[11px] text-ink-muted/50">
                    0{index + 1}
                  </span>
                </div>
                <h3 className="mt-5 text-[1.1rem] font-semibold text-ink">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-relaxed text-ink-muted">{item.body}</p>
              </article>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
