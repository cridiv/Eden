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
    captured: "Git in the tracked folder",
    merged: "Three-way, line by line",
  },
  {
    icon: LeafIcon,
    title: "Other files",
    captured: "Hashes of declared paths",
    merged: "Take the changed side; both changed conflicts",
  },
  {
    icon: PodIcon,
    title: "Packages",
    captured: "Installed package list and lockfiles",
    merged: "Union of additions; version clashes conflict",
  },
  {
    icon: RingsIcon,
    title: "Database schema",
    captured: "Migration files",
    merged: "Run in order on the merged machine",
  },
  {
    icon: FruitIcon,
    title: "Database rows",
    captured: "Postgres logical decoding",
    merged: "Compared by primary key",
  },
  {
    icon: BeeIcon,
    title: "Services",
    captured: "Manifest, processes and ports",
    merged: "Union; a port claimed twice conflicts",
  },
];

export default function Tracked() {
  return (
    <section className="relative bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 pb-24 sm:px-8 sm:pb-28 lg:px-12 lg:pb-36">
        <div className="border-t border-ink/10 pt-16">
          <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)] lg:items-end lg:gap-16">
            <h2 className="reveal font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              What gets tracked.
            </h2>
            <p className="reveal max-w-md text-[1.06rem] leading-relaxed text-ink-muted lg:justify-self-end">
              Each machine declares what matters in <code className="rounded bg-ink/[0.06] px-1.5 py-0.5 font-mono text-[0.85em]">eden.yaml</code>. Anything
              outside it is not merged.
            </p>
          </div>

          <div className="mt-14 grid gap-4 sm:grid-cols-2 lg:grid-cols-3 lg:gap-5">
            {ITEMS.map((item) => (
              <div
                key={item.title}
                className="reveal rounded-2xl border border-ink/10 bg-surface p-6 transition-colors hover:border-forest/30"
              >
                <div className="flex items-center gap-3">
                  <span className="flex size-10 items-center justify-center rounded-xl bg-forest/10 text-forest">
                    <item.icon className="size-5" />
                  </span>
                  <h3 className="text-[1.05rem] font-semibold text-ink">{item.title}</h3>
                </div>
                <dl className="mt-5 grid gap-3 text-sm leading-relaxed">
                  <div>
                    <dt className="font-mono text-[10px] uppercase tracking-[0.16em] text-ink-muted/60">
                      Captured
                    </dt>
                    <dd className="mt-0.5 text-ink-muted">{item.captured}</dd>
                  </div>
                  <div>
                    <dt className="font-mono text-[10px] uppercase tracking-[0.16em] text-ink-muted/60">
                      Merged
                    </dt>
                    <dd className="mt-0.5 text-ink-muted">{item.merged}</dd>
                  </div>
                </dl>
              </div>
            ))}
          </div>

          <p className="reveal mt-10 max-w-3xl text-sm leading-relaxed text-ink-muted/80">
            Not tracked: process memory, open connections, caches, logs, temp files and machine
            identity. Secrets should stay out of tracked paths, because tracked content is
            stored in history.
          </p>
        </div>
      </div>
    </section>
  );
}
