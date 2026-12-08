"use client";

import { useState } from "react";
import { Button, Dialog, EmptyState, ErrorNotice, Input } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import { useReloadItems } from "@/lib/items";
import { formatPoints, usePlanItems } from "@/lib/sprints";

type Project = Schemas["Project"];
type Sprint = Schemas["Sprint"];
type WorkItem = Schemas["WorkItem"];

/** Picks backlog items to put into a sprint. */
export function PlanItemsDialog({
  project,
  sprint,
  candidates,
  onClose,
}: {
  project: Project;
  /** Null keeps the dialog closed. */
  sprint: Sprint | null;
  /** Items that can go in: not in a sprint, not done, in rank order. */
  candidates: readonly WorkItem[];
  onClose: () => void;
}) {
  return (
    <Dialog open={sprint !== null} onClose={onClose} title={sprint ? `Add items to ${sprint.name}` : "Add items"}>
      {sprint && (
        <Picker key={sprint.id} project={project} sprint={sprint} candidates={candidates} onDone={onClose} />
      )}
    </Dialog>
  );
}

function Picker({
  project,
  sprint,
  candidates,
  onDone,
}: {
  project: Project;
  sprint: Sprint;
  candidates: readonly WorkItem[];
  onDone: () => void;
}) {
  const plan = usePlanItems(project.id);
  const reload = useReloadItems(project.id);
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [filter, setFilter] = useState("");
  const [failure, setFailure] = useState<unknown>(null);

  const query = filter.trim().toLowerCase();
  const shown = query
    ? candidates.filter((i) => i.title.toLowerCase().includes(query) || i.key.toLowerCase().includes(query))
    : candidates;
  // Picked items that a reload took away (planned elsewhere, done) no longer count.
  const picked = candidates.filter((i) => selected.has(i.id));
  const points = picked.reduce((sum, i) => sum + (i.estimate ?? 0), 0);

  function toggle(id: string) {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  async function confirm() {
    setFailure(null);
    try {
      await plan.mutateAsync({ items: picked, sprintId: sprint.id });
      onDone();
    } catch (error) {
      setFailure(error);
    }
  }

  if (candidates.length === 0) {
    return (
      <div className="flex flex-col gap-4">
        <EmptyState
          title="Nothing to add"
          description="Every item that is not done is already in a sprint. Add items in the backlog first."
        />
        <div className="flex justify-end">
          <Button onClick={onDone}>Close</Button>
        </div>
      </div>
    );
  }

  const stale = failure instanceof ApiError && (failure.isStale || failure.status === 404);

  return (
    <div className="flex flex-col gap-4">
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              <Button size="sm" onClick={() => reload().then(() => setFailure(null))}>
                Reload
              </Button>
            )
          }
        />
      )}
      {candidates.length > 8 && (
        <Input
          type="search"
          aria-label="Filter items"
          placeholder="Filter by title or key"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        />
      )}

      <ul className="flex max-h-80 flex-col divide-y divide-line overflow-y-auto rounded-md border border-line">
        {shown.map((item) => (
          <li key={item.id}>
            <label
              className={cx(
                "flex cursor-pointer items-center gap-3 px-3 py-2 hover:bg-surface",
                selected.has(item.id) && "bg-brand-soft/40",
              )}
            >
              <input
                type="checkbox"
                checked={selected.has(item.id)}
                onChange={() => toggle(item.id)}
                className="size-4 accent-brand"
              />
              <span className="font-mono text-code text-ink-muted">{item.key}</span>
              <span className="rounded-pill border border-line px-2 text-small text-ink-muted">
                {project.levels[item.level]}
              </span>
              <span className="min-w-0 flex-1 truncate text-body text-ink" title={item.title}>
                {item.title}
              </span>
              {item.estimate !== null && (
                <span className="font-mono text-code text-ink-muted">{formatPoints(item.estimate)}</span>
              )}
            </label>
          </li>
        ))}
        {shown.length === 0 && <li className="px-3 py-6 text-center text-body text-ink-muted">No item matches.</li>}
      </ul>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-small text-ink-muted" aria-live="polite">
          {picked.length === 0
            ? "Pick the items to work on in this sprint."
            : `${picked.length} ${picked.length === 1 ? "item" : "items"} · ${formatPoints(points)}`}
        </p>
        <div className="flex gap-2">
          <Button variant="ghost" onClick={onDone}>
            Cancel
          </Button>
          <Button variant="primary" onClick={confirm} pending={plan.isPending} disabled={picked.length === 0}>
            {picked.length > 1 ? `Add ${picked.length} items` : "Add item"}
          </Button>
        </div>
      </div>
    </div>
  );
}
