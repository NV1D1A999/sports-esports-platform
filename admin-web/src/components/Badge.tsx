import type { ReactNode } from "react";

type Tone = "default" | "blue" | "green" | "amber" | "red" | "violet" | "muted";

const TONES: Record<Tone, string> = {
  default: "bg-card2 text-fog border-line",
  blue: "bg-[#2E7DFF]/15 text-oddblue border-[#2E7DFF]/30",
  green: "bg-[#22C55E]/15 text-[#4ADE80] border-[#22C55E]/30",
  amber: "bg-[#F59E0B]/15 text-[#FBBF24] border-[#F59E0B]/30",
  red: "bg-[#EF4444]/15 text-[#F87171] border-[#EF4444]/30",
  violet: "bg-[#8B5CF6]/15 text-[#A78BFA] border-[#8B5CF6]/30",
  muted: "bg-transparent text-muted border-line",
};

export function Badge({
  tone = "default",
  children,
}: {
  tone?: Tone;
  children: ReactNode;
}) {
  return (
    <span
      className={`inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}
