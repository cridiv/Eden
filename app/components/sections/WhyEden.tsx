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
    <section id="why" className="bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid items-end gap-12 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)] lg:gap-20">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              Git merges code. Eden merges the{" "}
              <span className="text-forest">whole machine.</span>
            </h2>
            <p className="mt-6 max-w-xl text-[1.06rem] leading-relaxed text-ink-muted">
              A fork can add a database column, install a library, start a worker and edit the
              same file as another fork. Eden records every change in a commit, then merges the
              recorded changes.
            </p>
          </div>

          <div className="reveal rounded-3xl bg-forest p-8 text-paper">
            <blockquote className="font-heading text-[1.75rem] leading-[1.15] tracking-[-0.01em]">
              “Merges apply recorded changes. They never rerun commands.”
            </blockquote>
          </div>
        </div>

        <div className="mt-16 grid gap-5 sm:grid-cols-3">
          {PILLARS.map((pillar) => (
            <div
              key={pillar.title}
              className="reveal rounded-3xl border border-line-light bg-surface p-7"
            >
              <pillar.icon className="size-6 text-forest" />
              <h3 className="mt-5 text-[1.1rem] font-semibold text-ink">{pillar.title}</h3>
              <p className="mt-2 text-[15px] leading-relaxed text-ink-muted">{pillar.body}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
