import { BranchIcon, FruitIcon, KnotIcon, RingsIcon } from "@/components/site/icons";

const CASES = [
  {
    icon: BranchIcon,
    title: "Parallel agents",
    body: "Give several agents the same starting point, let each work in its own fork, and merge what grew.",
  },
  {
    icon: RingsIcon,
    title: "Migration rehearsals",
    body: "Try a schema change in a fork, merge it with another fork's data, and let the tests decide.",
  },
  {
    icon: FruitIcon,
    title: "Database experiments",
    body: "Row-level changes from Postgres logical decoding, compared by primary key.",
  },
  {
    icon: KnotIcon,
    title: "Keep the failed fork",
    body: "A merge that fails apply or tests stays intact for inspection. The base is untouched.",
  },
];

export default function UseCases() {
  return (
    <section id="use-cases" className="bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid gap-12 lg:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)] lg:gap-16">
          <div className="reveal lg:sticky lg:top-28 lg:self-start">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              One garden, many ways to grow.
            </h2>
            <p className="mt-5 max-w-sm text-[1.06rem] leading-relaxed text-ink-muted">
              Wherever forking a live machine is cheaper than rebuilding one from scratch.
            </p>
          </div>

          <div className="grid gap-5 sm:grid-cols-2">
            {CASES.map((item) => (
              <article
                key={item.title}
                className="reveal rounded-3xl border border-line-light bg-surface p-7 transition-colors hover:border-forest"
              >
                <span className="flex size-11 items-center justify-center rounded-full bg-forest text-paper">
                  <item.icon className="size-5" />
                </span>
                <h3 className="mt-6 text-[1.15rem] font-semibold text-ink">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-relaxed text-ink-muted">{item.body}</p>
              </article>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
