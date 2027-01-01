import type { AnchorHTMLAttributes, ReactNode } from "react";

type Variant = "action" | "paper" | "dark" | "ink";

type ActionButtonProps = AnchorHTMLAttributes<HTMLAnchorElement> & {
  variant?: Variant;
  children: ReactNode;
};

const VARIANTS: Record<Variant, string> = {
  action:
    "bg-action text-action-on shadow-[inset_0_1px_0_rgb(255_255_255/0.24),0_0_0_1px_rgb(var(--action-edge)),0_1px_2px_rgb(16_32_30/0.16)]",
  paper:
    "bg-paper text-night shadow-[inset_0_1px_0_rgb(255_255_255/0.65),0_0_0_1px_rgb(224_218_200),0_1px_2px_rgb(7_20_14/0.18)]",
  dark:
    "bg-night-2 text-paper shadow-[inset_0_1px_0_rgb(255_255_255/0.08),0_0_0_1px_rgb(28_58_42),0_1px_2px_rgb(0_0_0/0.24)]",
  ink:
    "bg-ink text-paper shadow-[inset_0_1px_0_rgb(255_255_255/0.16),0_0_0_1px_rgb(16_38_26),0_1px_2px_rgb(16_38_26/0.2)]",
};

export default function ActionButton({
  variant = "action",
  className = "",
  children,
  ...props
}: ActionButtonProps) {
  return (
    <a
      {...props}
      className={`group relative inline-flex shrink-0 items-center justify-center font-normal tracking-[0.01em] whitespace-nowrap select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-leaf-bright hover:brightness-[1.06] press-sink rounded-full h-[var(--hero-button)] min-h-0 min-w-0 px-[var(--hero-cta-pad)] text-[length:var(--hero-cta)] ${VARIANTS[variant]} ${className}`}
    >
      <span className="relative z-[2] grid grid-cols-1 grid-rows-1 items-center justify-items-center">
        <span className="col-start-1 row-start-1 inline-flex items-center justify-center gap-1.5 leading-none transition-transform duration-200 ease-out group-hover:translate-x-0.5 motion-reduce:transition-none motion-reduce:group-hover:translate-x-0">
          {children}
        </span>
      </span>
    </a>
  );
}
