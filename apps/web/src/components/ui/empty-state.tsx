import type { ReactNode } from "react";

/** What a list shows when it has nothing in it: what goes here, and how to add it. */
export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description?: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-line-strong px-6 py-12 text-center">
      <p className="font-display text-heading text-ink">{title}</p>
      {description && <p className="max-w-sm text-body text-ink-muted">{description}</p>}
      {action}
    </div>
  );
}
