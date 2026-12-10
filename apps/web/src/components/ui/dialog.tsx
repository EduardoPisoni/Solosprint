"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";
import { cx } from "@/lib/cx";

/**
 * A modal dialog on the native <dialog> element, so focus trapping, Escape
 * and the backdrop come from the browser. Controlled: `open` shows it and
 * `onClose` fires on Escape, a backdrop click or the close button.
 */
export function Dialog({
  open,
  onClose,
  title,
  children,
  footer,
  after,
  className,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
  footer?: ReactNode;
  /** Below the footer: secondary content, such as a history, that the buttons do not act on. */
  after?: ReactNode;
  className?: string;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onClose={(e) => {
        // The close event is queued: if the dialog was opened again before it
        // fired, it belongs to the previous opening and must not close this one.
        if (!e.currentTarget.open) onClose();
      }}
      onClick={(e) => {
        // A click on the dialog element itself, not its content, is the backdrop.
        if (e.target === e.currentTarget) onClose();
      }}
      className={cx(
        "m-auto w-full max-w-lg rounded-lg border border-line bg-surface-raised p-0 text-ink",
        "backdrop:bg-ink/40",
        className,
      )}
    >
      <div className="flex flex-col gap-4 p-6">
        <div className="flex items-start justify-between gap-4">
          <h2 id={titleId} className="font-display text-heading">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded-sm px-1 text-heading leading-none text-ink-muted hover:text-ink"
          >
            ×
          </button>
        </div>
        {children}
        {footer && <div className="flex justify-end gap-2">{footer}</div>}
        {after}
      </div>
    </dialog>
  );
}
