import HoloMosaic from "@/components/react-bits/HoloMosaic";

export default function HeroBackground() {
  return (
    <div aria-hidden="true" className="absolute inset-0 overflow-hidden bg-night">
      <HoloMosaic />
    </div>
  );
}
