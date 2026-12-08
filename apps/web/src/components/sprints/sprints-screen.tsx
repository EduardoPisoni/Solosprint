"use client";

import { useMemo, useState } from "react";
import { useCurrentProject } from "@/components/projects/project-shell";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import { useProjectItems, useReloadItems } from "@/lib/items";
import {
  doneColumnIds,
  formatDay,
  formatPoints,
  formatRange,
  groupSprints,
  itemsInSprint,
  nextSprint,
  plannableItems,
  progressLabel,
  sprintStatus,
  statusLabel,
  summarizeSprint,
  usePlanItems,
  useSprints,
  useToday,
  type SprintStatus,
} from "@/lib/sprints";
import { DeleteSprintDialog } from "./delete-sprint-dialog";
import { PlanItemsDialog } from "./plan-items-dialog";
import { SprintFormDialog, type SprintDialogTarget } from "./sprint-form-dialog";

type Project = Schemas["Project"];
type Sprint = Schemas["Sprint"];
type WorkItem = Schemas["WorkItem"];

/** Which dialog is open. Sprints are named by id and looked up in fresh data. */
type Open =
  | null
  | { kind: "create" }
  | { kind: "edit"; id: string }
  | { kind: "delete"; id: string }
  | { kind: "plan"; id: string };

/** The project's sprints, by status, with the items planned into each. */
export function SprintsScreen() {
  const project = useCurrentProject();
  return project && <SprintsView project={project} />;
}

function SprintsView({ project }: { project: Project }) {
  const sprints = useSprints(project.id);
  const items = useProjectItems(project.id);
  // Null on the server and while hydrating: statuses depend on the user's day.
  const today = useToday();
  const [open, setOpen] = useState<Open>(null);

  const failed = sprints.isError ? sprints : items.isError ? items : null;
  const ready = sprints.data && items.data && today;

  return (
    <section aria-labelledby="sprints" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="sprints" className="font-display text-heading text-ink">
          Sprints
        </h2>
        {ready && sprints.data.length > 0 && (
          <Button variant="primary" onClick={() => setOpen({ kind: "create" })}>
            New sprint
          </Button>
        )}
      </div>

      {failed ? (
        <ErrorNotice
          error={failed.error}
          action={
            <Button size="sm" onClick={() => failed.refetch()} pending={failed.isFetching}>
              Try again
            </Button>
          }
        />
      ) : !ready ? (
        <div className="flex justify-center py-12 text-ink-muted">
          <Spinner label="Loading sprints" className="size-6" />
        </div>
      ) : sprints.data.length === 0 ? (
        <EmptyState
          title="No sprints yet"
          description="A sprint is a short time box, usually a week, with the items you mean to finish in it."
          action={
            <Button variant="primary" onClick={() => setOpen({ kind: "create" })}>
              Plan the first sprint
            </Button>
          }
        />
      ) : (
        <SprintList project={project} sprints={sprints.data} items={items.data} today={today} onOpen={setOpen} />
      )}

      {ready && (
        <Dialogs
          project={project}
          sprints={sprints.data}
          items={items.data}
          today={today}
          open={open}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

function Dialogs({
  project,
  sprints,
  items,
  today,
  open,
  onClose,
}: {
  project: Project;
  sprints: Sprint[];
  items: WorkItem[];
  today: string;
  open: Open;
  onClose: () => void;
}) {
  const find = (id: string) => sprints.find((s) => s.id === id);
  const done = useMemo(() => doneColumnIds(project), [project]);

  let form: SprintDialogTarget | null = null;
  if (open?.kind === "create") form = { mode: "create" };
  if (open?.kind === "edit") {
    const sprint = find(open.id);
    if (sprint) form = { mode: "edit", sprint };
  }

  let toDelete: { sprint: Sprint; items: number } | null = null;
  if (open?.kind === "delete") {
    const sprint = find(open.id);
    if (sprint) toDelete = { sprint, items: itemsInSprint(items, sprint.id).length };
  }

  const toPlan = open?.kind === "plan" ? (find(open.id) ?? null) : null;

  return (
    <>
      <SprintFormDialog projectId={project.id} sprints={sprints} today={today} target={form} onClose={onClose} />
      <DeleteSprintDialog projectId={project.id} target={toDelete} onClose={onClose} />
      <PlanItemsDialog
        project={project}
        sprint={toPlan}
        candidates={toPlan ? plannableItems(items, done) : []}
        onClose={onClose}
      />
    </>
  );
}

const groupTitles: Record<SprintStatus, string> = {
  active: "Current",
  planned: "Coming up",
  finished: "Finished",
};

function SprintList({
  project,
  sprints,
  items,
  today,
  onOpen,
}: {
  project: Project;
  sprints: Sprint[];
  items: WorkItem[];
  today: string;
  onOpen: (open: Open) => void;
}) {
  const groups = groupSprints(sprints, today);
  const plan = usePlanItems(project.id);
  const reload = useReloadItems(project.id);
  const [planError, setPlanError] = useState<unknown>(null);

  function move(moving: readonly WorkItem[], sprintId: string | null) {
    setPlanError(null);
    plan.mutate({ items: moving, sprintId }, { onError: setPlanError });
  }

  const stale = planError instanceof ApiError && (planError.isStale || planError.status === 404);

  return (
    <div className="flex flex-col gap-8">
      {planError !== null && (
        <ErrorNotice
          error={planError}
          action={
            stale && (
              <Button size="sm" onClick={() => reload().then(() => setPlanError(null))}>
                Reload
              </Button>
            )
          }
        />
      )}
      {groups.active.length === 0 && (
        <p className="rounded-md border border-dashed border-line-strong px-4 py-3 text-body text-ink-muted">
          No sprint is running today.
          {groups.planned[0] && ` ${groups.planned[0].name} starts ${formatDay(groups.planned[0].startDate)}.`}
        </p>
      )}
      {(["active", "planned", "finished"] as const).map(
        (status) =>
          groups[status].length > 0 && (
            <section key={status} aria-labelledby={`sprints-${status}`} className="flex flex-col gap-3">
              <h3 id={`sprints-${status}`} className="text-label text-ink-muted">
                {groupTitles[status]}
              </h3>
              {groups[status].map((sprint) => (
                <SprintCard
                  key={sprint.id}
                  project={project}
                  sprint={sprint}
                  items={itemsInSprint(items, sprint.id)}
                  next={status === "finished" ? nextSprint(sprints, sprint, today) : undefined}
                  today={today}
                  busy={plan.isPending}
                  onOpen={onOpen}
                  onMove={move}
                />
              ))}
            </section>
          ),
      )}
    </div>
  );
}

function SprintCard({
  project,
  sprint,
  items,
  next,
  today,
  busy,
  onOpen,
  onMove,
}: {
  project: Project;
  sprint: Sprint;
  /** The sprint's items, in rank order. */
  items: WorkItem[];
  /** Where unfinished items of a finished sprint would go. */
  next?: Sprint;
  today: string;
  /** Items are being moved: no other move until that is saved. */
  busy: boolean;
  onOpen: (open: Open) => void;
  onMove: (items: readonly WorkItem[], sprintId: string | null) => void;
}) {
  const status = sprintStatus(sprint, today);
  const done = doneColumnIds(project);
  const summary = summarizeSprint(items, done);
  const unfinished = items.filter((i) => !done.has(i.columnId));
  const columns = new Map(project.columns.map((c) => [c.id, c]));
  // Points when there are any, item counts otherwise.
  const byPoints = summary.points > 0;
  const percent = Math.round(
    byPoints ? (summary.pointsDone / summary.points) * 100 : (summary.done / Math.max(summary.items, 1)) * 100,
  );
  // Finished sprints start folded: their story is told; the counts say enough.
  const [expanded, setExpanded] = useState(status !== "finished");
  const listId = `sprint-items-${sprint.id}`;

  return (
    <article
      aria-label={sprint.name}
      className={cx(
        "flex flex-col gap-3 rounded-lg border bg-surface-raised p-5",
        status === "active" ? "border-brand" : "border-line",
      )}
    >
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <h4 className="font-display text-heading text-ink wrap-break-word">{sprint.name}</h4>
            <span
              className={cx(
                "rounded-pill px-2 py-0.5 text-small",
                status === "active" && "bg-brand-soft text-brand-ink",
                status === "planned" && "bg-surface text-ink-muted",
                status === "finished" && "bg-flow-soft text-ink",
              )}
            >
              {statusLabel[status]}
            </span>
          </div>
          <p className="text-small text-ink-muted">
            {formatRange(sprint.startDate, sprint.endDate)}
            {status === "active" && ` · ${progressLabel(sprint, today)}`}
          </p>
          {sprint.goal && <p className="text-body text-ink wrap-break-word">{sprint.goal}</p>}
        </div>
        <div className="flex flex-wrap gap-1">
          {status !== "finished" && (
            <Button size="sm" onClick={() => onOpen({ kind: "plan", id: sprint.id })}>
              Add items
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => onOpen({ kind: "edit", id: sprint.id })}>
            Edit
          </Button>
          <Button size="sm" variant="ghost" onClick={() => onOpen({ kind: "delete", id: sprint.id })}>
            Delete
          </Button>
        </div>
      </header>

      {items.length > 0 && (
        <div className="flex flex-col gap-2">
          <p className="text-small text-ink-muted">
            {summary.done} of {summary.items} {summary.items === 1 ? "item" : "items"} done
            {summary.points > 0 && ` · ${formatPoints(summary.pointsDone)} of ${formatPoints(summary.points)}`}
            {summary.unestimated > 0 && ` · ${summary.unestimated} without estimate`}
          </p>
          <div
            role="progressbar"
            aria-label={`${sprint.name}: ${byPoints ? "points" : "items"} done`}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={percent}
            className="h-1.5 overflow-hidden rounded-pill bg-surface"
          >
            <div className="h-full rounded-pill bg-flow" style={{ width: `${percent}%` }} />
          </div>
        </div>
      )}

      {status === "finished" && unfinished.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-surface px-3 py-2">
          <p className="text-small text-ink">
            {unfinished.length} unfinished {unfinished.length === 1 ? "item" : "items"} left over.
          </p>
          <div className="flex gap-1">
            {next && (
              <Button size="sm" onClick={() => onMove(unfinished, next.id)} disabled={busy}>
                Move to {next.name}
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => onMove(unfinished, null)} disabled={busy}>
              Back to backlog
            </Button>
          </div>
        </div>
      )}

      {items.length === 0 ? (
        <p className="text-body text-ink-muted">
          {status === "finished" ? "Nothing was planned into this sprint." : "No items yet. Add some from the backlog."}
        </p>
      ) : (
        <>
          <button
            type="button"
            onClick={() => setExpanded((e) => !e)}
            aria-expanded={expanded}
            aria-controls={listId}
            className="w-fit rounded-sm text-small text-ink-muted hover:text-ink"
          >
            {expanded ? "Hide items" : `Show ${items.length} ${items.length === 1 ? "item" : "items"}`}
          </button>
          {expanded && (
            <ol id={listId} className="flex flex-col divide-y divide-line rounded-md border border-line">
              {items.map((item) => {
                const column = columns.get(item.columnId);
                const isDone = done.has(item.columnId);
                return (
                  <li key={item.id} className="group flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
                    <span className="font-mono text-code text-ink-muted">{item.key}</span>
                    <span className="rounded-pill border border-line px-2 text-small text-ink-muted">
                      {project.levels[item.level]}
                    </span>
                    <span
                      className={cx("min-w-0 flex-1 truncate text-body", isDone ? "text-ink-muted line-through" : "text-ink")}
                      title={item.title}
                    >
                      {item.title}
                    </span>
                    {item.estimate !== null && (
                      <span className="font-mono text-code text-ink-muted">{formatPoints(item.estimate)}</span>
                    )}
                    {column && (
                      <span
                        className={cx(
                          "rounded-pill px-2 py-0.5 text-small",
                          column.category === "done" && "bg-flow-soft text-ink",
                          column.category === "in_progress" && "bg-brand-soft text-brand-ink",
                          column.category === "todo" && "bg-surface text-ink-muted",
                        )}
                      >
                        {column.name}
                      </span>
                    )}
                    <button
                      type="button"
                      onClick={() => onMove([item], null)}
                      disabled={busy}
                      aria-label={`Take ${item.key} out of ${sprint.name}`}
                      title="Back to the backlog"
                      className={cx(
                        "flex size-7 items-center justify-center rounded-sm text-body text-ink-muted hover:bg-surface hover:text-ink",
                        "disabled:cursor-not-allowed disabled:opacity-30",
                        "opacity-100 md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100",
                      )}
                    >
                      <span aria-hidden>↩</span>
                    </button>
                  </li>
                );
              })}
            </ol>
          )}
        </>
      )}
    </article>
  );
}
