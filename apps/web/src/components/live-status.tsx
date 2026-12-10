"use client";

import { useLiveStatus, type LiveStatus as Status } from "@/lib/events";
import { cx } from "@/lib/cx";

const labels: Record<Status, { text: string; title: string }> = {
  connecting: { text: "Connecting", title: "Connecting to live updates." },
  live: { text: "Live", title: "Changes from other tabs and devices show up here as they happen." },
  offline: { text: "Offline", title: "Live updates are down. Retrying; what you see may be out of date." },
};

/** Whether changes made elsewhere reach this tab. */
export function LiveStatus() {
  const status = useLiveStatus();
  const { text, title } = labels[status];
  return (
    <p
      role="status"
      title={title}
      className="inline-flex items-center gap-2 rounded-pill bg-surface-raised px-3 py-1 font-mono text-code text-ink-muted"
    >
      <span
        aria-hidden
        className={cx(
          "size-2 rounded-pill",
          status === "live" ? "bg-flow" : status === "offline" ? "bg-danger" : "bg-line-strong",
        )}
      />
      {text}
    </p>
  );
}
