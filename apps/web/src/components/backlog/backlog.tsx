"use client";

import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
  type DragMoveEvent,
  type DragOverEvent,
  type DragStartEvent,
} from "@dnd-kit/core";
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useId, useMemo, useState } from "react";
import { useCurrentProject } from "@/components/projects/project-shell";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import {
  LAST_LEVEL,
  buildTree,
  dropBody,
  movePosition,
  parentIds,
  projectDrop,
  rowsWhileDragging,
  useMoveItem,
  useProjectItems,
  useReloadItems,
  visibleRows,
  type TreeRow,
} from "@/lib/items";
import { categoryLabel } from "@/lib/projects";
import { useSprints, useToday } from "@/lib/sprints";
import { DeleteItemDialog } from "./delete-item-dialog";
import { ItemFormDialog, type ItemDialogTarget } from "./item-form-dialog";

type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];
type Sprint = Schemas["Sprint"];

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
  // The backlog works without sprints; they only add a label and a field.
  const sprints = useSprints(project.id);
  const sprintList = sprints.data ?? [];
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
        <Tree project={project} items={items.data} sprints={sprintList} onOpen={setOpen} />
      )}

      {items.data && (
        <Dialogs project={project} items={items.data} sprints={sprintList} open={open} onClose={() => setOpen(null)} />
      )}
    </section>
  );
}

function Dialogs({
  project,
  items,
  sprints,
  open,
  onClose,
}: {
  project: Project;
  items: WorkItem[];
  sprints: Sprint[];
  open: Open;
  onClose: () => void;
}) {
  const find = (id: string) => items.find((i) => i.id === id);
  const today = useToday();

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
      <ItemFormDialog project={project} items={items} sprints={sprints} today={today} target={form} onClose={onClose} />
      <DeleteItemDialog projectId={project.id} target={toDelete} onClose={onClose} />
    </>
  );
}

/** Width of one level of indentation, in pixels: 1.5rem. A drag this far sideways changes the depth by one. */
const INDENT_PX = 24;

function Tree({
  project,
  items,
  sprints,
  onOpen,
}: {
  project: Project;
  items: WorkItem[];
  sprints: Sprint[];
  onOpen: (open: Open) => void;
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const rows = useMemo(() => visibleRows(buildTree(items), collapsed), [items, collapsed]);
  const withChildren = useMemo(() => parentIds(items), [items]);

  const move = useMoveItem(project.id);
  const reload = useReloadItems(project.id);
  const [moveError, setMoveError] = useState<unknown>(null);

  // The drag in progress: the row, the row it is over, and how far sideways it went.
  const [drag, setDrag] = useState<{ activeId: string; overId: string; offsetX: number } | null>(null);
  const dragRows = useMemo(() => (drag ? rowsWhileDragging(rows, drag.activeId) : rows), [rows, drag]);
  const lastChildOf = (parentId: string) => items.findLast((i) => i.parentId === parentId)?.id;
  const projection = drag
    ? projectDrop(dragRows, drag.activeId, drag.overId, drag.offsetX, INDENT_PX, lastChildOf)
    : null;

  // A stable id keeps dnd-kit's accessibility ids the same on server and client.
  const dndId = useId();
  const sensors = useSensors(
    // A few pixels of movement before a drag starts, so a click on the handle stays a click.
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  function toggle(id: string) {
    setCollapsed((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function send(item: WorkItem, body: Schemas["UpdateItem"]) {
    setMoveError(null);
    move.mutate({ item, body }, { onError: setMoveError });
  }

  function onMove(row: TreeRow, direction: "up" | "down") {
    const position = movePosition(row, direction);
    if (position) send(row.item, { position });
  }

  function onDragStart({ active }: DragStartEvent) {
    setDrag({ activeId: String(active.id), overId: String(active.id), offsetX: 0 });
  }
  function onDragMove({ delta }: DragMoveEvent) {
    setDrag((d) => d && { ...d, offsetX: delta.x });
  }
  function onDragOver({ over }: DragOverEvent) {
    setDrag((d) => d && over && { ...d, overId: String(over.id) });
  }
  function onDragEnd({ over }: DragEndEvent) {
    const row = drag && rows.find((r) => r.item.id === drag.activeId);
    const body = row && over && projection && dropBody(row.item, projection, row);
    setDrag(null);
    if (!row || !body) return;
    // Show the item where it landed, even under a collapsed parent.
    if (projection?.parentId && collapsed.has(projection.parentId)) toggle(projection.parentId);
    send(row.item, body);
  }

  const byId = new Map(items.map((i) => [i.id, i]));
  const keyOf = (id: string | number) => byId.get(String(id))?.key ?? "item";
  const placeOf = (): string => {
    if (!projection) return "";
    const parent = projection.parentId ? byId.get(projection.parentId) : undefined;
    return parent ? ` under ${parent.key}` : " at the top level";
  };
  const announcements: Announcements = {
    onDragStart: ({ active }) => `Picked up ${keyOf(active.id)}.`,
    onDragOver: ({ active, over }) => (over ? `${keyOf(active.id)} is over ${keyOf(over.id)}${placeOf()}.` : ""),
    onDragEnd: ({ active, over }) => (over ? `${keyOf(active.id)} dropped${placeOf()}.` : `${keyOf(active.id)} dropped.`),
    onDragCancel: ({ active }) => `Moving ${keyOf(active.id)} was cancelled.`,
  };

  const columns = new Map(project.columns.map((c) => [c.id, c]));
  const sprintNames = new Map(sprints.map((s) => [s.id, s.name]));
  const stale = moveError instanceof ApiError && (moveError.isStale || moveError.status === 404);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-small text-ink-muted">
          {items.length} {items.length === 1 ? "item" : "items"}
          <span className="hidden sm:inline"> · Drag ⠿ to reorder; drag sideways to change the parent.</span>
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

      <DndContext
        id={dndId}
        sensors={sensors}
        collisionDetection={closestCenter}
        accessibility={{ announcements }}
        onDragStart={onDragStart}
        onDragMove={onDragMove}
        onDragOver={onDragOver}
        onDragEnd={onDragEnd}
        onDragCancel={() => setDrag(null)}
      >
        <SortableContext items={dragRows.map((r) => r.item.id)} strategy={verticalListSortingStrategy}>
          <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
            {dragRows.map((row) => {
              const active = drag?.activeId === row.item.id;
              return (
                <ItemRow
                  key={row.item.id}
                  row={row}
                  depth={active && projection ? projection.depth : row.depth}
                  dragging={active}
                  levelLabel={project.levels[row.item.level]}
                  childLabel={row.item.level < LAST_LEVEL ? project.levels[row.item.level + 1] : undefined}
                  column={columns.get(row.item.columnId)}
                  sprintName={row.item.sprintId ? sprintNames.get(row.item.sprintId) : undefined}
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
        </SortableContext>
      </DndContext>
    </div>
  );
}

function ItemRow({
  row,
  depth,
  dragging,
  levelLabel,
  childLabel,
  column,
  sprintName,
  busy,
  onToggle,
  onEdit,
  onAddChild,
  onDelete,
  onMove,
}: {
  row: TreeRow;
  /** Depth to show the row at: where a drag would drop it, while it is dragged. */
  depth: number;
  dragging: boolean;
  levelLabel: string;
  /** Name of the level right below, when the item can have children. */
  childLabel?: string;
  column?: Schemas["Column"];
  /** The sprint the item is planned into, if any. */
  sprintName?: string;
  /** A move is on its way to the API: no other move until it is in. */
  busy: boolean;
  onToggle: () => void;
  onEdit: () => void;
  onAddChild: () => void;
  onDelete: () => void;
  onMove: (direction: "up" | "down") => void;
}) {
  const { item, descendants, expanded } = row;
  const done = column?.category === "done";
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition } = useSortable({
    id: item.id,
    disabled: busy,
  });

  return (
    <li
      ref={setNodeRef}
      className={cx(
        "group flex flex-wrap items-center gap-x-3 gap-y-1 bg-surface-raised py-2 pr-3",
        dragging && "relative z-10 rounded-md shadow-lg ring-1 ring-line-strong",
      )}
      style={{
        // Indent by depth; the toggle column keeps titles aligned at each level.
        paddingLeft: `${0.25 + depth * 1.5}rem`,
        // Rows only move up and down; sideways movement is shown as depth.
        transform: CSS.Translate.toString(transform && { ...transform, x: 0 }),
        transition,
      }}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        {...attributes}
        {...listeners}
        aria-label={`Drag ${item.key}`}
        title={busy ? "Saving the last move" : `Drag ${item.key}`}
        className={cx(
          "flex size-6 touch-none items-center justify-center rounded-sm text-ink-muted hover:bg-surface hover:text-ink",
          busy ? "cursor-wait opacity-30" : dragging ? "cursor-grabbing" : "cursor-grab",
        )}
      >
        <span aria-hidden>⠿</span>
      </button>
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

      {(dragging || !expanded) && descendants > 0 && (
        <span className="text-small text-ink-muted">+{descendants}</span>
      )}
      {item.estimate !== null && (
        <span className="font-mono text-code text-ink-muted" title="Estimate">
          {item.estimate} pt
        </span>
      )}
      {sprintName && (
        <span
          className="max-w-40 truncate rounded-pill border border-brand px-2 py-0.5 text-small text-brand-ink"
          title={`In ${sprintName}`}
        >
          {sprintName}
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
