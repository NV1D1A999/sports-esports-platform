import type { ReactNode } from "react";
import { Icon, ICONS } from "./icons";

export function StatCard({
  label,
  value,
  sub,
  icon,
  accent = false,
}: {
  label: string;
  value: string;
  sub?: string;
  icon: keyof typeof ICONS;
  accent?: boolean;
}) {
  return (
    <div className="rounded-card border border-line bg-card p-5">
      <div className="flex items-start justify-between gap-2">
        <p className="text-sm text-muted">{label}</p>
        <span
          className={`flex h-9 w-9 items-center justify-center rounded-lg ${
            accent ? "bg-brand/20 text-oddblue" : "bg-card2 text-muted"
          }`}
        >
          <Icon d={ICONS[icon]} className="h-5 w-5" />
        </span>
      </div>
      <p className="mt-2 text-2xl font-semibold tabular-nums text-fog">
        {value}
      </p>
      {sub ? <p className="mt-1 text-xs text-muted">{sub}</p> : null}
    </div>
  );
}

export function Card({
  title,
  action,
  children,
  className = "",
}: {
  title?: string;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`rounded-card border border-line bg-card ${className}`}>
      {title ? (
        <header className="flex items-center justify-between border-b border-line px-5 py-4">
          <h2 className="text-base font-semibold text-fog">{title}</h2>
          {action}
        </header>
      ) : null}
      <div className="p-5">{children}</div>
    </section>
  );
}
