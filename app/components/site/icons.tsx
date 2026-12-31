import type { ReactNode } from "react";

type IconProps = { className?: string };

function Icon({ className, children }: IconProps & { children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      className={className}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {children}
    </svg>
  );
}

export function BranchIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="6" cy="18" r="2.1" />
      <circle cx="6" cy="5" r="2.1" />
      <circle cx="18" cy="9" r="2.1" />
      <path d="M6 7.1v8.8" />
      <path d="M6 12.5c4 0 5.8-1 7.5-2.5" />
    </Icon>
  );
}

export function LeafIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M5 19C5 11.5 10 6 19 5c0 9-5 14-14 14Z" />
      <path d="M5 19c3.5-4.5 7.5-7.5 11.5-9.5" />
    </Icon>
  );
}

export function PodIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 3.5c5 3.2 6.2 9.2 0 17-6.2-7.8-5-13.8 0-17Z" />
      <path d="M12 6.5v11" />
    </Icon>
  );
}

export function RingsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="8" />
      <circle cx="12" cy="12" r="5" />
      <circle cx="12" cy="12" r="2" />
    </Icon>
  );
}

export function FruitIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="14.5" r="5.2" />
      <path d="M12 9.3c0-2.6 1.8-4.3 4.3-4.3" />
      <path d="M12 9.3c-1.6-.4-2.8-1.4-3.4-2.8 1.8-.4 3.1.3 3.4 2.8Z" />
    </Icon>
  );
}

export function BeeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <ellipse cx="12" cy="14.5" rx="5" ry="4" />
      <path d="M9.5 11c-2.8-2.6-5.5-.8-4.6 1.5.6 1.5 2.7 1.7 4.6.9" />
      <path d="M14.5 11c2.8-2.6 5.5-.8 4.6 1.5-.6 1.5-2.7 1.7-4.6.9" />
      <path d="M10 14.5h4M10.5 17h3" />
    </Icon>
  );
}

export function KnotIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 8.5c4.2-4 7.2 3 8 6 1 3.4 3.5 4.5 8 1" />
      <path d="M4 15.5c4.2 4 7.2-3 8-6 1-3.4 3.5-4.5 8-1" />
    </Icon>
  );
}

export function CheckIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4.5 12.5l4.5 4.5 10-10.5" />
    </Icon>
  );
}
