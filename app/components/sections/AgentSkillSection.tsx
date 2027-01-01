import ActionButton from "@/components/ui/ActionButton";
import CopyButton from "@/components/ui/CopyButton";

const SKILL_INSTALL = "npx skills add cridiv/Eden";
const SKILL_URL = "https://github.com/cridiv/Eden/blob/main/skills/eden/SKILL.md";
const RAW_SKILL_URL = "https://raw.githubusercontent.com/cridiv/Eden/main/skills/eden/SKILL.md";

const SAMPLE_PROMPT =
  "Checkpoint web as base, fork agent-a and agent-b, preview eden merge agent-a agent-b --into main --dry-run, and ask me before resolving any conflicts.";

const AGENTS = ["Claude Code", "Codex", "Cursor", "Antigravity", "Gemini CLI"];

export default function AgentSkillSection() {
  return (
    <section id="agents" className="bg-night text-night-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid items-start gap-12 lg:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)] lg:gap-16">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-paper">
              Connect to <span className="text-leaf-glow">your agents.</span>
            </h2>
            <p className="mt-6 max-w-md text-[1.06rem] leading-relaxed text-night-muted">
              Shipped with a portable{" "}
              <code className="rounded-full border border-line-dark bg-night-2 px-2.5 py-0.5 font-mono text-[0.85em] text-leaf-glow">
                SKILL.md
              </code>{" "}
              so coding agents know every command and merge-safety guardrail out of the box.
            </p>

            <div className="mt-7 flex flex-wrap gap-2">
              {AGENTS.map((agent) => (
                <span
                  key={agent}
                  className="rounded-full border border-line-dark bg-night-2 px-3 py-1 font-mono text-[11.5px] text-night-ink"
                >
                  {agent}
                </span>
              ))}
            </div>

            <div className="mt-8 flex flex-wrap items-center gap-3">
              <ActionButton
                href={SKILL_URL}
                target="_blank"
                rel="noopener noreferrer"
                variant="action"
              >
                Read SKILL.md
                <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
                  <path
                    d="M4.5 11.5l7-7M6 4.5h5.5V10"
                    stroke="currentColor"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </ActionButton>
              <ActionButton
                href={RAW_SKILL_URL}
                target="_blank"
                rel="noopener noreferrer"
                variant="dark"
              >
                Raw file
              </ActionButton>
            </div>
          </div>

          <div className="reveal grid gap-4">
            <div className="flex flex-col gap-3 rounded-3xl border border-line-dark bg-night-2 p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
              <code className="min-w-0 break-all font-mono text-[13px] text-night-ink">
                <span className="mr-2 select-none text-leaf-bright">$</span>
                {SKILL_INSTALL}
              </code>
              <CopyButton text={SKILL_INSTALL} className="self-start sm:self-center" />
            </div>

            <div className="rounded-3xl border border-line-dark bg-night-2 p-6">
              <div className="flex items-start justify-between gap-4">
                <p className="font-mono text-[13px] leading-relaxed text-night-ink">
                  &ldquo;{SAMPLE_PROMPT}&rdquo;
                </p>
                <CopyButton text={SAMPLE_PROMPT} className="shrink-0" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
