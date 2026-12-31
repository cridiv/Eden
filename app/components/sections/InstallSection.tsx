import Image from "next/image";
import CopyButton from "@/components/ui/CopyButton";
import { CheckIcon } from "@/components/site/icons";

const REQUIREMENTS = [
  "A Linux host (x86-64 or arm64) with KVM and kernel 6.17 or later",
  "Virtax installed on one server, with access to cluster.toml",
  "An oci image with Git and Postgres",
  "Postgres wal_level=logical, with primary keys on merged tables",
  "Go 1.26+ to build the CLI and services from source",
];

const INSTALL = "git clone https://github.com/cridiv/Eden\ncd Eden && sh platform/scripts/build.sh";

export default function InstallSection() {
  return (
    <section id="install" className="relative overflow-hidden bg-paper text-ink">
      <div className="mx-auto w-full max-w-7xl px-5 py-24 sm:px-8 sm:py-28 lg:px-12 lg:py-36">
        <div className="grid items-center gap-14 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,0.85fr)] lg:gap-20">
          <div className="reveal">
            <h2 className="font-heading text-[clamp(3rem,5.2vw,4.25rem)] font-medium leading-[1.02] tracking-[-0.02em] text-ink">
              Plant your first <span className="text-forest">checkpoint.</span>
            </h2>
            <p className="mt-6 max-w-xl text-[1.06rem] leading-relaxed text-ink-muted">
              Start from source today. Clone the repository, build the CLI and the guest
              service, then point them at a Virtax cluster.
            </p>

            <div className="mt-8 flex w-full max-w-xl flex-col gap-3 rounded-2xl border border-ink/10 bg-surface p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
              <div className="min-w-0 font-mono text-[11.5px] leading-relaxed text-ink/85 sm:text-[12px]">
                <div className="break-all">
                  <span className="mr-2 select-none text-forest">$</span>
                  git clone https://github.com/cridiv/Eden
                </div>
                <div className="mt-1 break-all">
                  <span className="mr-2 select-none text-forest">$</span>
                  cd Eden &amp;&amp; sh platform/scripts/build.sh
                </div>
              </div>
              <CopyButton text={INSTALL} variant="light" className="self-start sm:self-center" />
            </div>
            <p className="mt-3 text-xs leading-relaxed text-ink-muted/70">
              The one-line installer is still being written — building from source works today.
            </p>

            <ul className="mt-9 grid gap-3">
              {REQUIREMENTS.map((item) => (
                <li key={item} className="flex gap-3 text-[15px] leading-relaxed text-ink-muted">
                  <CheckIcon className="mt-0.5 size-4 shrink-0 text-forest" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="reveal relative">
            <div className="relative aspect-square w-full overflow-hidden rounded-[2rem] bg-forest/10 shadow-[0_40px_80px_-40px_rgba(16,38,26,0.5)]">
              <Image
                src="/images/seed-sprout.webp"
                alt="A seed splitting open with a glowing sprout in dark soil."
                fill
                sizes="(min-width: 1024px) 40vw, 92vw"
                className="object-cover"
              />
              <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-night/70 via-night/10 to-transparent p-5 pt-20">
                <p className="font-mono text-[11px] uppercase tracking-[0.2em] text-paper/80">
                  Every merge starts with a seed
                </p>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
