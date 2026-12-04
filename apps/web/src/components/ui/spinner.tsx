import { cx } from "@/lib/cx";

/** An indeterminate loading indicator. Give it a label when it stands alone. */
export function Spinner({ label = "Loading", className }: { label?: string; className?: string }) {
  return (
    <span
      role="status"
      aria-label={label}
      className={cx(
        "inline-block size-4 animate-spin rounded-pill border-2 border-current border-r-transparent",
        className,
      )}
    />
  );
}
