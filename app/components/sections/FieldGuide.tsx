import Image from "next/image";

const CARDS = [
  {
    image: "/images/branching-tree.webp",
    tag: "Fork",
    title: "Two branches, one base",
    body: "Forking a point gives each worker a live machine and its own session identity — a fork can never reuse its parent's.",
    alt: "A branching tree whose limbs each carry a different fruit.",
  },
  {
    image: "/images/seed-sprout.webp",
    tag: "Checkpoint & commit",
    title: "What changed, sealed",
    body: "The before-capture hook seals the pending commit; the Virtax point and the Eden commit are recorded together.",
    alt: "A seed splitting open into a glowing sprout.",
  },
  {
    image: "/images/grafted-merge.webp",
    tag: "Merge",
    title: "Graft the recorded changes",
    body: "A new fork of the shared base receives the merged plan — files, migrations, rows, packages and services.",
    alt: "Two flowering trees grafted into one healthy tree.",
  },
  {
    image: "/images/conflict-knot.webp",
    tag: "Conflict",
    title: "Both changed it differently",
    body: "Eden reports the knot instead of guessing. A person or agent resolves it before the merge proceeds.",
    alt: "Two vines crossing and knotting around a thorn, one side wilting.",
  },
];

export default function FieldGuide() {
  return (
    <section id="concepts" className="relative overflow-hidden bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="reveal max-w-3xl">
          <h2 className="font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
            The field guide.
          </h2>
          <p className="mt-5 max-w-xl text-[1.06rem] leading-relaxed text-ink-muted">
            Four ideas carry the whole system. Everything else in Eden is a variation on
            these.
          </p>
        </div>

        <div className="mt-14 grid grid-cols-2 gap-4 sm:gap-6 lg:grid-cols-4">
          {CARDS.map((card) => (
            <article key={card.tag} className="reveal group">
              <div className="relative aspect-[4/5] overflow-hidden rounded-[1.5rem] bg-forest/10">
                <Image
                  src={card.image}
                  alt={card.alt}
                  fill
                  sizes="(min-width: 1024px) 23vw, 45vw"
                  className="object-cover transition-transform duration-700 ease-out group-hover:scale-[1.04]"
                />
                <span className="absolute left-3 top-3 rounded-full bg-paper/85 px-3 py-1 font-mono text-[10px] uppercase tracking-[0.14em] text-ink backdrop-blur-sm">
                  {card.tag}
                </span>
              </div>
              <h3 className="mt-4 text-[1.05rem] font-semibold leading-snug text-ink">
                {card.title}
              </h3>
              <p className="mt-1.5 text-[14.5px] leading-relaxed text-ink-muted">{card.body}</p>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
