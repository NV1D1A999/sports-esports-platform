import { Icon, ICONS } from "./icons";

export function EmptyState({
  title,
  hint,
  onRetry,
  retryLabel,
}: {
  title: string;
  hint?: string;
  onRetry?: () => void;
  retryLabel?: string;
}) {
  return (
    <div className="flex flex-col items-center justify-center rounded-card border border-line bg-card px-6 py-12 text-center">
      <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-card2 text-muted">
        <Icon d={ICONS.trophy} className="h-6 w-6" />
      </div>
      <p className="text-base font-semibold text-fog">{title}</p>
      {hint ? <p className="mt-1 max-w-sm text-sm leading-relaxed text-muted">{hint}</p> : null}
      {onRetry ? (
        <button
          type="button"
          onClick={onRetry}
          className="mt-4 rounded-lg border border-brand bg-brand/10 px-4 py-2 text-sm font-medium text-oddblue transition-colors duration-base hover:bg-brand/20"
        >
          {retryLabel ?? "重试"}
        </button>
      ) : null}
    </div>
  );
}
