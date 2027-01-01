import { BranchIcon, FruitIcon, KnotIcon, RingsIcon } from "@/components/site/icons";

const CARDS = [
  {
    icon: BranchIcon,
    title: "Fork",
    body: "Forking a point gives each worker a live machine and its own session identity.",
  },
  {
    icon: FruitIcon,
    title: "Checkpoint & commit",
    body: "The before-capture hook seals the pending commit alongside the Virtax point.",
  },
  {
    icon: RingsIcon,
    title: "Merge",
    body: "A new fork of the shared base receives the merged files, migrations, rows, packages and services.",
  },
  {
    icon: KnotIcon,
    title: "Conflict",
    body: "Eden reports the knot instead of guessing. Resolve it before the merge proceeds.",
  },
];

export default function FieldGuide() {
  return (
    <section id="concepts" className="bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="reveal max-w-2xl">
          <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
            The field guide.
          </h2>
          <p className="mt-5 max-w-lg text-[1.06rem] leading-relaxed text-ink-muted">
            Four ideas carry the whole system.
          </p>
        </div>

        <div className="mt-14 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
          {CARDS.map((card) => (
            <article
              key={card.title}
              className="reveal flex flex-col rounded-3xl border border-line-light bg-surface p-7 transition-colors hover:border-forest"
            >
              <span className="flex size-11 items-center justify-center rounded-full bg-forest text-paper">
                <card.icon className="size-5" />
              </span>
              <h3 className="mt-6 text-[1.15rem] font-semibold leading-snug text-ink">
                {card.title}
              </h3>
              <p className="mt-2 text-[15px] leading-relaxed text-ink-muted">{card.body}</p>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
