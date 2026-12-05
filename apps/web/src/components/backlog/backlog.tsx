"use client";

import { useMemo, useState } from "react";
import { useCurrentProject } from "@/components/projects/project-shell";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import {
  LAST_LEVEL,
  buildTree,
  movePosition,
  parentIds,
  useProjectItems,
  useReloadItems,
  useUpdateItem,
  visibleRows,
  type TreeRow,
} from "@/lib/items";
import { categoryLabel } from "@/lib/projects";
import { DeleteItemDialog } from "./delete-item-dialog";
import { ItemFormDialog, type ItemDialogTarget } from "./item-form-dialog";

type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];

/** Which dialog is open. Items are named by id and looked up in fresh data. */
type Open =
  | null
  | { kind: "create"; parentId?: string }
  | { kind: "edit"; id: string }
  | { kind: "delete"; id: string };

/** Every item of the project as a tree, in rank order. */
export function Backlog() {
  const project = useCurrentProject();
  return project && <BacklogView project={project} />;
}

function BacklogView({ project }: { project: Project }) {
  const items = useProjectItems(project.id);
  const [open, setOpen] = useState<Open>(null);

  return (
    <section aria-labelledby="backlog" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="backlog" className="font-display text-heading text-ink">
          Backlog
        </h2>
        {items.data && items.data.length > 0 && (
          <Button variant="primary" onClick={() => setOpen({ kind: "create" })}>
            Add item
          </Button>
        )}
      </div>

      {items.isPending ? (
        <div className="flex justify-center py-12 text-ink-muted">
          <Spinner label="Loading items" className="size-6" />
        </div>
      ) : items.isError ? (
        <ErrorNotice
          error={items.error}
          action={
            <Button size="sm" onClick={() => items.refetch()} pending={items.isFetching}>
              Try again
            </Button>
          }
        />
      ) : items.data.length === 0 ? (
        <EmptyState
          title="The backlog is empty"
          description={`Start with a ${project.levels[0].toLowerCase()}, then break it down into ${project.levels
            .slice(1)
            .map((l) => l.toLowerCase())
            .join(", ")}.`}
          action={
            <Button variant="primary" onClick={() => setOpen({ kind: "create" })}>
              Add the first item
            </Button>
          }
        />
      ) : (
        <Tree project={project} items={items.data} onOpen={setOpen} />
      )}

      {items.data && <Dialogs project={project} items={items.data} open={open} onClose={() => setOpen(null)} />}
    </section>
  );
}

function Dialogs({
  project,
  items,
  open,
  onClose,
}: {
  project: Project;
  items: WorkItem[];
  open: Open;
  onClose: () => void;
}) {
  const find = (id: string) => items.find((i) => i.id === id);

  let form: ItemDialogTarget | null = null;
  if (open?.kind === "create") form = { mode: "create", parent: open.parentId ? find(open.parentId) : undefined };
  if (open?.kind === "edit") {
    const item = find(open.id);
    if (item) form = { mode: "edit", item };
  }

  let toDelete: { item: WorkItem; descendants: number } | null = null;
  if (open?.kind === "delete") {
    const item = find(open.id);
    if (item) toDelete = { item, descendants: items.filter((i) => i.ancestors.includes(item.id)).length };
  }

  return (
    <>
      <ItemFormDialog project={project} items={items} target={form} onClose={onClose} />
      <DeleteItemDialog projectId={project.id} target={toDelete} onClose={onClose} />
    </>
  );
}

function Tree({ project, items, onOpen }: { project: Project; items: WorkItem[]; onOpen: (open: Open) => void }) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const rows = useMemo(() => visibleRows(buildTree(items), collapsed), [items, collapsed]);
  const withChildren = useMemo(() => parentIds(items), [items]);

  const move = useUpdateItem(project.id);
  const reload = useReloadItems(project.id);
  const [moveError, setMoveError] = useState<unknown>(null);

  function toggle(id: string) {
    setCollapsed((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function onMove(row: TreeRow, direction: "up" | "down") {
    const position = movePosition(row, direction);
    if (!position) return;
    setMoveError(null);
    move.mutate({ item: row.item, body: { position } }, { onError: setMoveError });
  }

  const columns = new Map(project.columns.map((c) => [c.id, c]));
  const stale = moveError instanceof ApiError && (moveError.isStale || moveError.status === 404);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-small text-ink-muted">
          {items.length} {items.length === 1 ? "item" : "items"}
        </p>
        {withChildren.size > 0 && (
          <div className="flex gap-1">
            <Button size="sm" variant="ghost" onClick={() => setCollapsed(new Set())}>
              Expand all
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setCollapsed(new Set(withChildren))}>
              Collapse all
            </Button>
          </div>
        )}
      </div>

      {moveError !== null && (
        <ErrorNotice
          error={moveError}
          action={
            stale && (
              <Button size="sm" onClick={() => reload().then(() => setMoveError(null))}>
                Reload
              </Button>
            )
          }
        />
      )}

      <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
        {rows.map((row) => {
          const column = columns.get(row.item.columnId);
          return (
            <ItemRow
              key={row.item.id}
              row={row}
              levelLabel={project.levels[row.item.level]}
              childLabel={row.item.level < LAST_LEVEL ? project.levels[row.item.level + 1] : undefined}
              column={column}
              moving={move.isPending && move.variables?.item.id === row.item.id}
              busy={move.isPending}
              onToggle={() => toggle(row.item.id)}
              onEdit={() => onOpen({ kind: "edit", id: row.item.id })}
              onAddChild={() => onOpen({ kind: "create", parentId: row.item.id })}
              onDelete={() => onOpen({ kind: "delete", id: row.item.id })}
              onMove={(direction) => onMove(row, direction)}
            />
          );
        })}
      </ol>
    </div>
  );
}

function ItemRow({
  row,
  levelLabel,
  childLabel,
  column,
  moving,
  busy,
  onToggle,
  onEdit,
  onAddChild,
  onDelete,
  onMove,
}: {
  row: TreeRow;
  levelLabel: string;
  /** Name of the level right below, when the item can have children. */
  childLabel?: string;
  column?: Schemas["Column"];
  moving: boolean;
  busy: boolean;
  onToggle: () => void;
  onEdit: () => void;
  onAddChild: () => void;
  onDelete: () => void;
  onMove: (direction: "up" | "down") => void;
}) {
  const { item, depth, descendants, expanded } = row;
  const done = column?.category === "done";

  return (
    <li
      className="group flex flex-wrap items-center gap-x-3 gap-y-1 py-2 pr-3"
      // Indent by depth; the toggle column keeps titles aligned at each level.
      style={{ paddingLeft: `${0.75 + depth * 1.5}rem` }}
    >
      <span className="flex w-6 justify-center">
        {descendants > 0 && (
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={expanded}
            aria-label={`${expanded ? "Collapse" : "Expand"} ${item.key}`}
            className="flex size-6 items-center justify-center rounded-sm text-ink-muted hover:bg-surface hover:text-ink"
          >
            <svg
              aria-hidden
              viewBox="0 0 16 16"
              className={cx("size-3.5 transition-transform duration-[120ms]", expanded && "rotate-90")}
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M6 3l5 5-5 5" />
            </svg>
          </button>
        )}
      </span>

      <span className="font-mono text-code text-ink-muted">{item.key}</span>
      <span className="rounded-pill border border-line px-2 text-small text-ink-muted">{levelLabel}</span>

      <button
        type="button"
        onClick={onEdit}
        className={cx(
          "min-w-0 flex-1 truncate rounded-sm text-left text-body hover:underline",
          done ? "text-ink-muted line-through" : "text-ink",
        )}
        title={item.title}
      >
        {item.title}
      </button>

      {!expanded && descendants > 0 && (
        <span className="text-small text-ink-muted">+{descendants}</span>
      )}
      {item.estimate !== null && (
        <span className="font-mono text-code text-ink-muted" title="Estimate">
          {item.estimate} pt
        </span>
      )}
      {column && (
        <span
          className={cx(
            "rounded-pill px-2 py-0.5 text-small",
            column.category === "done" && "bg-flow-soft text-ink",
            column.category === "in_progress" && "bg-brand-soft text-brand-ink",
            column.category === "todo" && "bg-surface text-ink-muted",
          )}
          title={categoryLabel[column.category]}
        >
          {column.name}
        </span>
      )}

      {/* Shown on hover and on keyboard focus; always shown on touch screens. */}
      <span className="flex items-center gap-0.5 opacity-100 transition-opacity duration-[120ms] md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100">
        {moving && <span className="sr-only">Moving</span>}
        {childLabel && (
          <RowAction label={`Add a ${childLabel.toLowerCase()} under ${item.key}`} onClick={onAddChild}>
            +
          </RowAction>
        )}
        <RowAction label={`Move ${item.key} up`} onClick={() => onMove("up")} disabled={busy || !row.previousSiblingId}>
          ↑
        </RowAction>
        <RowAction label={`Move ${item.key} down`} onClick={() => onMove("down")} disabled={busy || !row.nextSiblingId}>
          ↓
        </RowAction>
        <RowAction label={`Delete ${item.key}`} onClick={onDelete} className="hover:text-danger">
          ✕
        </RowAction>
      </span>
    </li>
  );
}

function RowAction({
  label,
  onClick,
  disabled,
  className,
  children,
}: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  className?: string;
  children: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      title={label}
      className={cx(
        "flex size-7 items-center justify-center rounded-sm text-body text-ink-muted hover:bg-surface hover:text-ink",
        "disabled:cursor-not-allowed disabled:opacity-30 disabled:hover:bg-transparent",
        className,
      )}
    >
      <span aria-hidden>{children}</span>
    </button>
  );
}
