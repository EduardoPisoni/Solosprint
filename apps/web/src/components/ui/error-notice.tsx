import type { ReactNode } from "react";
import { errorMessage } from "@/lib/api";

/**
 * Shows a failed query or mutation. Danger always comes with a word
 * (BRAND.md), so the message is labelled, not just coloured.
 */
export function ErrorNotice({ error, action }: { error: unknown; action?: ReactNode }) {
  return (
    <div role="alert" className="flex items-center justify-between gap-4 rounded-md border border-danger px-4 py-3">
      <p className="text-body text-ink">
        <span className="font-medium text-danger">Error: </span>
        {errorMessage(error)}
      </p>
      {action}
    </div>
  );
}
