import CopyButton from "@/components/ui/CopyButton";

const COMMANDS = [
  'eden checkpoint web -m "base"',
  "eden fork base agent-a",
  "eden fork base agent-b",
  'eden commit agent-a -m "add retry count"',
  "eden merge agent-a agent-b --into main",
];

const COPY_TEXT = COMMANDS.join("\n");

export default function CliSection() {
  return (
    <section id="cli" className="bg-night-2 text-night-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid items-center gap-12 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] lg:gap-16">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-paper">
              One command line.{" "}
              <span className="text-leaf-glow">Full machine history.</span>
            </h2>
            <p className="mt-6 max-w-md text-[1.06rem] leading-relaxed text-night-muted">
              Git-style flags with the machine as a positional argument.
            </p>
            <a
              href="#install"
              className="mt-8 inline-flex min-h-12 items-center gap-2 rounded-full bg-paper px-7 py-3 text-sm font-medium text-night transition-colors hover:bg-leaf-glow focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
            >
              Get started
              <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
                <path
                  d="M8 3v10M4 9l4 4 4-4"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </a>
          </div>

          <div className="reveal">
            <div className="overflow-hidden rounded-3xl border border-line-dark bg-night">
              <div className="flex items-center justify-between gap-3 border-b border-line-dark px-5 py-3.5">
                <div className="flex items-center gap-1.5" aria-hidden="true">
                  <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
                  <span className="h-2.5 w-2.5 rounded-full bg-night-3" />
                  <span className="h-2.5 w-2.5 rounded-full bg-leaf-bright" />
                </div>
                <CopyButton text={COPY_TEXT} />
              </div>

              <div className="space-y-1.5 px-6 py-6 font-mono text-[13px] leading-relaxed">
                {COMMANDS.map((command) => (
                  <div key={command} className="break-all">
                    <span className="mr-2 select-none text-leaf-bright">$</span>
                    <span className="text-night-ink">{command}</span>
                  </div>
                ))}
                <div aria-hidden="true" className="h-3" />
                <div className="break-all text-night-muted">
                  → plan · 1 file · 1 migration · 1 row · 1 package · 1 service
                </div>
                <div className="text-night-muted">→ tests · passed</div>
                <div className="text-leaf-bright">✓ checkpoint cp_8f2a sealed</div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
