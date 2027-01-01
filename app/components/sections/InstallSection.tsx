import ActionButton from "@/components/ui/ActionButton";
import CopyButton from "@/components/ui/CopyButton";
import { CheckIcon } from "@/components/site/icons";

const REQUIREMENTS = [
  "Linux host (x86-64 or arm64) with KVM and kernel 6.17+",
  "Virtax installed with access to cluster.toml",
  "OCI image with Git and Postgres",
  "Postgres wal_level=logical with primary keys",
  "Go 1.26+ for go install (or use the prebuilt binary)",
];

const GO_INSTALL = "go install github.com/cridiv/Eden/platform/cmd/eden@v0.1.0\neden version";
const CURL_INSTALL = "curl -fsSL https://raw.githubusercontent.com/cridiv/Eden/main/install.sh | sh\neden version";
const SKILL_INSTALL = "npx skills add cridiv/Eden";

export default function InstallSection() {
  return (
    <section id="install" className="bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-32">
        <div className="grid items-start gap-12 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)] lg:gap-20">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(2.8rem,5vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              Plant your first <span className="text-forest">checkpoint.</span>
            </h2>
            <p className="mt-5 font-mono text-xs text-forest">
              Built with Virtax
            </p>

            <div className="mt-8 grid max-w-xl gap-4">
              <div className="flex flex-col gap-3 rounded-3xl border border-line-light bg-surface p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
                <div className="min-w-0 font-mono text-[12px] leading-relaxed text-ink">
                  <div className="break-all">
                    <span className="mr-2 select-none text-forest">$</span>
                    go install github.com/cridiv/Eden/platform/cmd/eden@v0.1.0
                  </div>
                  <div className="mt-1 break-all">
                    <span className="mr-2 select-none text-forest">$</span>
                    eden version
                  </div>
                </div>
                <CopyButton text={GO_INSTALL} variant="light" className="self-start sm:self-center" />
              </div>

              <div className="flex flex-col gap-3 rounded-3xl border border-line-light bg-surface p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
                <div className="min-w-0 font-mono text-[12px] leading-relaxed text-ink">
                  <div className="break-all">
                    <span className="mr-2 select-none text-forest">$</span>
                    curl -fsSL https://raw.githubusercontent.com/cridiv/Eden/main/install.sh | sh
                  </div>
                  <div className="mt-1 break-all">
                    <span className="mr-2 select-none text-forest">$</span>
                    eden version
                  </div>
                </div>
                <CopyButton text={CURL_INSTALL} variant="light" className="self-start sm:self-center" />
              </div>

              <div className="flex flex-col gap-3 rounded-3xl border border-line-light bg-surface p-5 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
                <div className="min-w-0 font-mono text-[12px] leading-relaxed text-ink">
                  <div className="break-all">
                    <span className="mr-2 select-none text-forest">$</span>
                    npx skills add cridiv/Eden
                  </div>
                </div>
                <CopyButton text={SKILL_INSTALL} variant="light" className="self-start sm:self-center" />
              </div>
            </div>

            <div className="mt-6 flex flex-wrap gap-3">
              <ActionButton
                href="https://github.com/cridiv/Eden"
                target="_blank"
                rel="noopener noreferrer"
                variant="action"
              >
                GitHub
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
            </div>
          </div>

          <ul className="reveal grid gap-4 rounded-3xl border border-line-light bg-surface p-8">
            {REQUIREMENTS.map((item) => (
              <li key={item} className="flex items-start gap-3 text-[15px] leading-relaxed text-ink-muted">
                <CheckIcon className="mt-1 size-4 shrink-0 text-forest" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  );
}
