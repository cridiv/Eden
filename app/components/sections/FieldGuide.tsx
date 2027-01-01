import {
  CommitVisual,
  ConflictVisual,
  ForkVisual,
  MergeVisual,
} from "@/components/ui/BentoVisuals";

const CARDS = [
  {
    Visual: ForkVisual,
    title: "Fork",
    body: "Forking a point gives each worker a live machine and its own session identity.",
  },
  {
    Visual: CommitVisual,
    title: "Checkpoint & commit",
    body: "The before-capture hook seals the pending commit alongside the Virtax point.",
  },
  {
    Visual: MergeVisual,
    title: "Merge",
    body: "A new fork of the shared base receives the merged files, migrations, rows, packages and services.",
  },
  {
    Visual: ConflictVisual,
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
              className="reveal flex flex-col rounded-3xl border border-line-light bg-surface p-5 transition-colors hover:border-forest"
            >
              <card.Visual />
              <h3 className="mt-5 px-1 text-[1.12rem] font-semibold leading-snug text-ink">
                {card.title}
              </h3>
              <p className="mt-2 px-1 pb-1 text-[14.5px] leading-relaxed text-ink-muted">
                {card.body}
              </p>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
