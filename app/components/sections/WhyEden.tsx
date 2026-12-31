import Image from "next/image";
import { BranchIcon, PodIcon, RingsIcon } from "@/components/site/icons";

const PILLARS = [
  {
    icon: BranchIcon,
    title: "Code & files",
    body: "Three-way, line by line — with git merge-file for the text both forks touched.",
  },
  {
    icon: RingsIcon,
    title: "Database",
    body: "Migrations in order, rows compared by primary key, applied in one transaction.",
  },
  {
    icon: PodIcon,
    title: "Packages & services",
    body: "Union of additions; version clashes and port collisions are reported as conflicts.",
  },
];

export default function WhyEden() {
  return (
    <section id="why" className="relative overflow-hidden bg-paper text-ink">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -left-40 top-10 size-[36rem] rounded-full blur-2xl"
        style={{
          background: "radial-gradient(closest-side, rgba(49,199,118,0.13), transparent)",
        }}
      />

      <div className="relative mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="grid items-center gap-14 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,0.85fr)] lg:gap-20">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              Git merges code. Eden merges the{" "}
              <span className="text-forest">whole machine.</span>
            </h2>
            <p className="mt-7 max-w-xl text-[1.06rem] leading-relaxed text-ink-muted">
              A fork can add a database column, install a library, start a worker and edit the
              same file as another fork. Eden records every change in a commit, then merges the
              recorded changes — never replaying commands, because a rerun can give a different
              result.
            </p>

            <figure className="mt-9 max-w-xl rounded-2xl border border-forest/15 bg-surface p-6 shadow-[0_18px_40px_-28px_rgba(16,38,26,0.35)]">
              <blockquote className="text-[1.15rem] font-medium leading-snug text-ink">
                “Merges apply recorded changes. They never rerun commands.”
              </blockquote>
              <figcaption className="mt-3 font-mono text-[11px] uppercase tracking-[0.18em] text-forest/70">
                The one rule behind every merge
              </figcaption>
            </figure>
          </div>

          <div className="reveal relative">
            <div className="relative aspect-[3/4] w-full overflow-hidden rounded-[2rem] bg-forest/10 shadow-[0_40px_80px_-40px_rgba(16,38,26,0.5)]">
              <Image
                src="/images/grafted-merge.webp"
                alt="Two flowering trees grafted into one healthy tree bearing both kinds of fruit."
                fill
                sizes="(min-width: 1024px) 40vw, 92vw"
                className="object-cover"
              />
              <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-night/70 via-night/10 to-transparent p-5 pt-16">
                <p className="font-mono text-[11px] uppercase tracking-[0.2em] text-paper/80">
                  Two trees, one graft
                </p>
              </div>
            </div>
            <div className="absolute -left-3 -top-4 hidden rotate-[-4deg] rounded-full border border-forest/15 bg-paper px-4 py-2 font-mono text-[11px] text-forest shadow-sm sm:block">
              merge plan · ready
            </div>
          </div>
        </div>

        <div className="mt-20 grid gap-8 border-t border-ink/10 pt-10 sm:grid-cols-3">
          {PILLARS.map((pillar) => (
            <div key={pillar.title} className="reveal">
              <pillar.icon className="size-6 text-forest" />
              <h3 className="mt-4 text-[1.05rem] font-semibold text-ink">{pillar.title}</h3>
              <p className="mt-1.5 text-[15px] leading-relaxed text-ink-muted">{pillar.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
