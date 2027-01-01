import {
  BeeIcon,
  BranchIcon,
  FruitIcon,
  LeafIcon,
  PodIcon,
  RingsIcon,
} from "@/components/site/icons";

const ITEMS = [
  {
    icon: BranchIcon,
    title: "Code",
    body: "Git in the tracked folder. Merged three-way, line by line.",
  },
  {
    icon: LeafIcon,
    title: "Other files",
    body: "Hashes of declared paths. Take the changed side; both changed conflicts.",
  },
  {
    icon: PodIcon,
    title: "Packages",
    body: "Installed list and lockfiles. Union of additions; version clashes conflict.",
  },
  {
    icon: RingsIcon,
    title: "Database schema",
    body: "Migration files, run in order on the merged machine.",
  },
  {
    icon: FruitIcon,
    title: "Database rows",
    body: "Postgres logical decoding, compared by primary key.",
  },
  {
    icon: BeeIcon,
    title: "Services",
    body: "Manifest, processes and ports. A port claimed twice conflicts.",
  },
];

export default function Tracked() {
  return (
    <section className="bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 pb-24 sm:px-8 sm:pb-28 lg:px-12 lg:pb-32">
        <div className="border-t border-line-light pt-20">
          <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)] lg:items-end lg:gap-16">
            <h2 className="reveal font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              What gets tracked.
            </h2>
            <p className="reveal max-w-md text-[1.06rem] leading-relaxed text-ink-muted lg:justify-self-end">
              Declared in{" "}
              <code className="rounded-full bg-surface px-2.5 py-0.5 font-mono text-[0.85em] text-ink border border-line-light">
                eden.yaml
              </code>
              .
            </p>
          </div>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {ITEMS.map((item) => (
              <div
                key={item.title}
                className="reveal rounded-3xl border border-line-light bg-surface p-7 transition-colors hover:border-forest"
              >
                <div className="flex items-center gap-3.5">
                  <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-paper text-forest">
                    <item.icon className="size-5" />
                  </span>
                  <h3 className="text-[1.08rem] font-semibold text-ink">{item.title}</h3>
                </div>
                <p className="mt-4 text-[15px] leading-relaxed text-ink-muted">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
