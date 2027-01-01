import Header from "@/components/site/Header";
import HeroBackground from "@/components/hero/HeroBackground";
import HeroGraph from "@/components/hero/HeroGraph";
import CopyButton from "@/components/ui/CopyButton";

const INSTALL = "git clone https://github.com/cridiv/Eden\ncd Eden && sh platform/scripts/build.sh";

export default function Hero() {
  return (
    <section
      id="top"
      className="relative isolate flex min-h-[100svh] flex-col overflow-hidden bg-night text-night-ink"
    >
      <HeroBackground />
      <Header />

      <div className="relative z-10 mx-auto flex w-full max-w-7xl flex-1 flex-col justify-center px-5 pt-32 pb-20 sm:px-8 sm:pt-36 lg:px-12">
        <div className="grid items-center gap-12 lg:grid-cols-[minmax(0,1.2fr)_minmax(0,0.9fr)] lg:gap-16">
          <div>
            <h1 className="hero-fade text-balance font-heading text-[clamp(3.1rem,5.4vw,5rem)] font-medium leading-[0.98] tracking-[-0.02em] text-paper">
              Pull requests for running machines.
            </h1>

            <p className="hero-fade hero-fade-1 mt-7 max-w-lg text-[1.06rem] leading-relaxed text-night-muted">
              Fork a running machine, let agents or people work in each fork, then merge the
              code, database rows, packages and services.
            </p>

            <div className="hero-fade hero-fade-2 mt-9 flex flex-wrap items-center gap-3">
              <a
                href="#how-it-works"
                className="inline-flex items-center gap-2 rounded-full bg-paper px-5 py-2 text-[13.5px] font-medium text-night transition-colors hover:bg-leaf-glow focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-leaf-bright"
              >
                See how it works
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
              <a
                href="https://github.com/cridiv/Eden"
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 rounded-full border border-line-dark bg-night-2 px-5 py-2 text-[13.5px] font-medium text-paper transition-colors hover:bg-night-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright"
              >
                View on GitHub
                <svg viewBox="0 0 16 16" className="size-3.5" fill="none" aria-hidden="true">
                  <path
                    d="M4.5 11.5l7-7M6 4.5h5.5V10"
                    stroke="currentColor"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </a>
            </div>

            <div className="hero-fade hero-fade-3 mt-10 flex w-full max-w-xl flex-col gap-3 rounded-2xl border border-line-dark bg-night-2 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-5">
              <div className="min-w-0 font-mono text-[12px] leading-relaxed text-night-ink">
                <div className="break-all">
                  <span className="mr-2 select-none text-leaf-bright">$</span>
                  git clone https://github.com/cridiv/Eden
                </div>
                <div className="mt-1 break-all">
                  <span className="mr-2 select-none text-leaf-bright">$</span>
                  cd Eden &amp;&amp; sh platform/scripts/build.sh
                </div>
              </div>
              <CopyButton text={INSTALL} className="self-start sm:self-center" />
            </div>
          </div>

          <div className="hero-card-rise flex justify-center lg:justify-end">
            <HeroGraph />
          </div>
        </div>
      </div>
    </section>
  );
}
