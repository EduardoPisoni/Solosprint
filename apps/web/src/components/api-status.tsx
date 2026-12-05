"use client";

import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api";
import { cx } from "@/lib/cx";

/** Whether the API, and the database behind it, can serve requests. */
export function ApiStatus() {
  const { data, isPending, isError } = useQuery({
    queryKey: ["ready"],
    queryFn: () => unwrap(api.GET("/ready")),
    retry: false,
    refetchInterval: 15_000,
  });

  const ready = data?.status === "ready";
  const label = isPending ? "Checking the API" : ready ? "API ready" : isError ? "API unreachable" : "API unavailable";

  return (
    <p role="status" className="inline-flex items-center gap-2 rounded-pill bg-surface-raised px-3 py-1 font-mono text-code text-ink-muted">
      <span
        aria-hidden
        className={cx("size-2 rounded-pill", isPending ? "bg-line-strong" : ready ? "bg-flow" : "bg-danger")}
      />
      {label}
    </p>
  );
}
