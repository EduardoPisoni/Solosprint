"use client";

import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  closestCorners,
  useDroppable,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
  type KeyboardCoordinateGetter,
} from "@dnd-kit/core";
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ItemFormDialog, type ItemDialogTarget } from "@/components/backlog/item-form-dialog";
import { EstimateDialog, type HeldMove } from "@/components/board/estimate-dialog";
import { useCurrentProject } from "@/components/projects/project-shell";
import { SprintPicker } from "@/components/sprints/sprint-picker";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  adjacentColumn,
  defaultSprint,
  dragOver,
  dropBody,
  itemsOutsideSprint,
  keyboardColumn,
  laneOf,
  lanesOf,
  ruleBlock,
  wip,
  type Lanes,
} from "@/lib/board";
import { cx } from "@/lib/cx";
import { LAST_LEVEL, useMoveItem, useProjectItems, useReloadItems } from "@/lib/items";
import {
  doneColumnIds,
  formatPoints,
  formatRange,
  itemsInSprint,
  progressLabel,
  sprintStatus,
  statusLabel,
  summarizeSprint,
  useSprints,
  useToday,
} from "@/lib/sprints";

type Project = Schemas["Project"];
type Sprint = Schemas["Sprint"];
type WorkItem = Schemas["WorkItem"];
type Column = Schemas["Column"];

/** The sprint's items on the project's columns. */
export function SprintBoard() {
  const project = useCurrentProject();
  return project && <BoardView project={project} />;
}

function BoardView({ project }: { project: Project }) {
  const sprints = useSprints(project.id);
  const items = useProjectItems(project.id);
  // Null on the server and while hydrating: which sprint is current depends on the user's day.
  const today = useToday();
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const [dialog, setDialog] = useState<ItemDialogTarget | null>(null);

  const failed = sprints.isError ? sprints : items.isError ? items : null;
  const ready = sprints.data && items.data && today;
  const sprint = ready ? defaultSprint(sprints.data, today, searchParams.get("sprint")) : undefined;

  function choose(id: string) {
    router.replace(`${pathname}?sprint=${id}`, { scroll: false });
  }

  return (
    <section aria-labelledby="board" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="board" className="font-display text-heading text-ink">
          Board
        </h2>
        {sprint && (
          <div className="flex flex-wrap items-center gap-2">
            <SprintPicker sprints={sprints.data!} today={today!} value={sprint.id} onChange={choose} />
            <Button
              variant="primary"
              onClick={() =>
                setDialog({
                  mode: "create",
                  level: LAST_LEVEL,
                  sprintId: sprint.id,
                  columnId: project.columns.find((c) => c.category === "todo")?.id,
                })
              }
            >
              Add item
            </Button>
          </div>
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
          <Spinner label="Loading the board" className="size-6" />
        </div>
      ) : !sprint ? (
        <EmptyState
          title="No sprint to show"
          description="The board shows the items of a sprint. Plan one first, then bring items into it from the backlog."
          action={
            <Link
              href={`/projects/${project.id}/sprints`}
              className="inline-flex h-10 items-center rounded-md bg-brand px-4 text-body font-medium text-on-brand hover:brightness-95"
            >
              Go to sprints
            </Link>
          }
        />
      ) : (
        <>
          <SprintHeader project={project} sprint={sprint} items={itemsInSprint(items.data, sprint.id)} today={today} />
          <Board
            key={sprint.id}
            project={project}
            sprint={sprint}
            allItems={items.data}
            onEdit={(item) => setDialog({ mode: "edit", item })}
          />
        </>
      )}

      {ready && (
        <ItemFormDialog
          project={project}
          items={items.data}
          sprints={sprints.data}
          today={today}
          target={dialog}
          onClose={() => setDialog(null)}
        />
      )}
    </section>
  );
}

function SprintHeader({
  project,
  sprint,
  items,
  today,
}: {
  project: Project;
  sprint: Sprint;
  items: WorkItem[];
  today: string;
}) {
  const status = sprintStatus(sprint, today);
  const summary = summarizeSprint(items, doneColumnIds(project));
  return (
    <div className="flex flex-col gap-1">
      <p className="text-small text-ink-muted">
        {formatRange(sprint.startDate, sprint.endDate)}
        {status === "active" ? ` · ${progressLabel(sprint, today)}` : ` · ${statusLabel[status]}`}
        {summary.items > 0 &&
          ` · ${summary.done} of ${summary.items} done` +
            (summary.points > 0 ? ` · ${formatPoints(summary.pointsDone)} of ${formatPoints(summary.points)}` : "")}
      </p>
      {sprint.goal && <p className="text-body text-ink wrap-break-word">{sprint.goal}</p>}
    </div>
  );
}

function Board({
  project,
  sprint,
  allItems,
  onEdit,
}: {
  project: Project;
  sprint: Sprint;
  /** Every item of the project, for parents' titles. */
  allItems: WorkItem[];
  onEdit: (item: WorkItem) => void;
}) {
  const items = useMemo(() => itemsInSprint(allItems, sprint.id), [allItems, sprint.id]);
  const byId = useMemo(() => new Map(allItems.map((i) => [i.id, i])), [allItems]);
  const base = useMemo(() => lanesOf(project, items), [project, items]);
  // WIP limits count the whole project, so each lane adds what the sprint does not show.
  const outside = useMemo(() => itemsOutsideSprint(allItems, sprint.id), [allItems, sprint.id]);

  const move = useMoveItem(project.id);
  const reload = useReloadItems(project.id);
  const [moveError, setMoveError] = useState<unknown>(null);
  // A move the WIP rule refused before it was sent, and one waiting for an estimate.
  const [full, setFull] = useState<Column | null>(null);
  const [held, setHeld] = useState<HeldMove | null>(null);

  // While a card is dragged, the lanes as they would be if dropped now.
  const [dragging, setDragging] = useState<{ id: string; lanes: Lanes } | null>(null);
  const lanes = dragging?.lanes ?? base;

  // The keyboard getter runs inside dnd-kit, outside render: it reads the
  // lanes of the drag in progress from here.
  const lanesRef = useRef(lanes);
  useLayoutEffect(() => {
    lanesRef.current = lanes;
  });
  const columnOrder = useMemo(() => project.columns.map((c) => c.id), [project.columns]);
  const coordinateGetter = useMemo<KeyboardCoordinateGetter>(
    () => (event, args) => {
      const step = event.code === "ArrowLeft" ? -1 : event.code === "ArrowRight" ? 1 : 0;
      const { active, droppableRects } = args.context;
      if (step === 0 || !active) return sortableKeyboardCoordinates(event, args);
      event.preventDefault();
      // ← and → go to the top of the next column; ↑ and ↓ move within one.
      const target = keyboardColumn(lanesRef.current, columnOrder, String(active.id), step);
      const rect = target ? droppableRects.get(target) : undefined;
      return rect ? { x: rect.left, y: rect.top } : undefined;
    },
    [columnOrder],
  );

  const dndId = useId();
  const sensors = useSensors(
    // A few pixels of movement before a drag starts, so a click on a card stays a click.
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter }),
  );

  // A card dropped into another column is a new element there, rendered
  // once the move shows: put the keyboard focus back on it then, or a
  // keyboard user loses their place.
  const refocus = useRef<{ id: string; column: string } | null>(null);
  useEffect(() => {
    const target = refocus.current;
    if (!target || laneOf(base, target.id) !== target.column) return;
    refocus.current = null;
    document.querySelector<HTMLElement>(`[data-card="${target.id}"]`)?.focus();
  }, [base]);

  /** Items of the project in a column, the card being moved left out. */
  const loadOf = (columnId: string, itemId: string) =>
    (outside[columnId] ?? 0) + base[columnId].filter((id) => id !== itemId).length;

  function send(item: WorkItem, body: Schemas["UpdateItem"]) {
    setMoveError(null);
    setFull(null);
    const block = body.columnId ? ruleBlock(project, item, body.columnId, loadOf(body.columnId, item.id)) : null;
    if (block) {
      refocus.current = null;
      if (block.rule === "wipLimits") setFull(block.column);
      else setHeld({ item, body, column: block.column });
      return;
    }
    move.mutate(
      { item, body },
      {
        onError: (error) => {
          refocus.current = null;
          // The rule was turned on in another tab: ask for the estimate as if it had been known.
          const column = project.columns.find((c) => c.id === body.columnId);
          if (error instanceof ApiError && error.status === 422 && error.fieldErrors.estimate && column) {
            setHeld({ item, body, column });
          } else {
            setMoveError(error);
          }
        },
      },
    );
  }

  function moveWithEstimate({ item, body }: HeldMove, estimate: number) {
    setHeld(null);
    // The card may have changed while the dialog was open: send its latest version.
    send({ ...(byId.get(item.id) ?? item), estimate }, { ...body, estimate });
  }

  function onDragStart({ active }: DragStartEvent) {
    setDragging({ id: String(active.id), lanes: base });
  }

  // Only moves between columns happen while dragging; the sortable list
  // animates moves within a column, and the drop applies them.
  function onDragOver({ active, over }: DragOverEvent) {
    if (!over) return;
    setDragging((d) => {
      if (!d || laneOf(d.lanes, String(active.id)) === laneOf(d.lanes, String(over.id))) return d;
      return { ...d, lanes: dragOver(d.lanes, String(active.id), String(over.id)) };
    });
  }


  function onDragEnd({ active, over, activatorEvent }: DragEndEvent) {
    const id = String(active.id);
    const final = dragging && over ? dragOver(dragging.lanes, id, String(over.id)) : null;
    setDragging(null);
    const item = byId.get(id);
    const body = final && dropBody(base, final, id);
    if (!item || !body) return;
    if (activatorEvent instanceof KeyboardEvent && body.columnId) refocus.current = { id, column: body.columnId };
    send(item, body);
  }

  function step(item: WorkItem, direction: -1 | 1) {
    const column = adjacentColumn(project, item.columnId, direction);
    if (column) send(item, { columnId: column.id });
  }

  const columnName = (id: string) => project.columns.find((c) => c.id === id)?.name ?? "a column";
  const keyOf = (id: string | number) => byId.get(String(id))?.key ?? "card";
  const whereIs = (id: string | number) => {
    if (!dragging) return "";
    const column = laneOf(dragging.lanes, String(id));
    return column ? ` in ${columnName(column)}` : "";
  };
  const announcements: Announcements = {
    onDragStart: ({ active }) => `Picked up ${keyOf(active.id)}.`,
    onDragOver: ({ active, over }) => (over ? `${keyOf(active.id)} is${whereIs(active.id)}.` : ""),
    onDragEnd: ({ active, over }) => (over ? `${keyOf(active.id)} dropped${whereIs(active.id)}.` : `${keyOf(active.id)} dropped.`),
    onDragCancel: ({ active }) => `Moving ${keyOf(active.id)} was cancelled.`,
  };

  const done = doneColumnIds(project);
  const stale = moveError instanceof ApiError && (moveError.isStale || moveError.status === 404);
  const activeItem = dragging ? byId.get(dragging.id) : undefined;

  return (
    <div className="flex flex-col gap-3">
      {full && (
        <div role="alert" className="flex items-center justify-between gap-4 rounded-md border border-danger px-4 py-3">
          <p className="text-body text-ink">
            <span className="font-medium text-danger">Column full: </span>
            {full.name} is at its WIP limit of {full.wipLimit}. Finish something there first, or raise the limit in the{" "}
            <Link href={`/projects/${project.id}`} className="underline">
              workflow rules
            </Link>
            .
          </p>
          <Button size="sm" variant="ghost" onClick={() => setFull(null)}>
            Dismiss
          </Button>
        </div>
      )}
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
      {items.length === 0 && (
        <p className="rounded-md border border-dashed border-line-strong px-4 py-3 text-body text-ink-muted">
          {sprint.name} has no items yet. Add one here, or plan items from the{" "}
          <Link href={`/projects/${project.id}/sprints`} className="text-ink underline">
            Sprints
          </Link>{" "}
          tab.
        </p>
      )}

      <DndContext
        id={dndId}
        sensors={sensors}
        collisionDetection={closestCorners}
        accessibility={{ announcements }}
        onDragStart={onDragStart}
        onDragOver={onDragOver}
        onDragEnd={onDragEnd}
        onDragCancel={() => setDragging(null)}
      >
        {/* Columns keep a readable width and scroll sideways when there are many. */}
        <div className="-mx-6 overflow-x-auto px-6 pb-2">
          <div className="flex min-w-fit gap-3">
            {project.columns.map((column, index) => (
              <Lane
                key={column.id}
                column={column}
                cards={lanes[column.id].map((id) => byId.get(id)!).filter(Boolean)}
                elsewhere={outside[column.id] ?? 0}
                project={project}
                byId={byId}
                done={done.has(column.id)}
                first={index === 0}
                last={index === project.columns.length - 1}
                draggingId={dragging?.id}
                busy={move.isPending}
                onEdit={onEdit}
                onStep={step}
              />
            ))}
          </div>
        </div>

        <DragOverlay>
          {activeItem && (
            <CardBody
              item={activeItem}
              project={project}
              parent={activeItem.parentId ? byId.get(activeItem.parentId) : undefined}
              done={done.has(laneOf(lanes, activeItem.id) ?? "")}
              lifted
            />
          )}
        </DragOverlay>
      </DndContext>

      <EstimateDialog held={held} onClose={() => setHeld(null)} onMove={moveWithEstimate} />
    </div>
  );
}

function Lane({
  column,
  cards,
  elsewhere,
  project,
  byId,
  done,
  first,
  last,
  draggingId,
  busy,
  onEdit,
  onStep,
}: {
  column: Column;
  cards: WorkItem[];
  /** Items of the project in this column that the sprint's board does not show. */
  elsewhere: number;
  project: Project;
  byId: Map<string, WorkItem>;
  done: boolean;
  first: boolean;
  last: boolean;
  draggingId?: string;
  busy: boolean;
  onEdit: (item: WorkItem) => void;
  onStep: (item: WorkItem, direction: -1 | 1) => void;
}) {
  // The column itself is a drop target, so an empty one can take a card.
  const { setNodeRef, isOver } = useDroppable({ id: column.id });
  const count = cards.length + elsewhere;
  const limit = wip(count, column.wipLimit);
  const points = cards.reduce((sum, i) => sum + (i.estimate ?? 0), 0);
  const headingId = `lane-${column.id}`;

  return (
    <section
      aria-labelledby={headingId}
      className={cx(
        "flex w-72 shrink-0 flex-col gap-2 rounded-lg border bg-surface p-2",
        limit.over ? "border-danger" : "border-line",
      )}
    >
      <header className="flex items-baseline justify-between gap-2 px-1 pt-1">
        <h3 id={headingId} className="truncate text-label text-ink" title={column.name}>
          {column.name}
        </h3>
        <span className="flex shrink-0 items-center gap-2 font-mono text-code">
          {points > 0 && <span className="text-ink-muted">{formatPoints(points)}</span>}
          <span
            className={cx(
              "rounded-pill border bg-surface-raised px-2",
              limit.over ? "border-danger text-danger" : "border-line text-ink-muted",
            )}
            title={
              (column.wipLimit ? `${count} items, WIP limit ${column.wipLimit}` : `${count} items`) +
              (elsewhere > 0 ? `, ${elsewhere} of them outside this sprint` : "")
            }
          >
            {limit.label}
          </span>
        </span>
      </header>
      {limit.over && <p className="px-1 text-small text-danger">Over the WIP limit: finish something first.</p>}

      <SortableContext id={column.id} items={cards.map((c) => c.id)} strategy={verticalListSortingStrategy}>
        <ol
          ref={setNodeRef}
          aria-labelledby={headingId}
          className={cx(
            "flex min-h-24 flex-1 flex-col gap-2 rounded-md p-0.5 transition-colors duration-[120ms]",
            isOver && cards.length === 0 && "bg-brand-soft/40",
          )}
        >
          {cards.map((item) => (
            <Card
              key={item.id}
              item={item}
              project={project}
              parent={item.parentId ? byId.get(item.parentId) : undefined}
              done={done}
              placeholder={item.id === draggingId}
              canLeft={!first}
              canRight={!last}
              busy={busy}
              onEdit={() => onEdit(item)}
              onStep={(direction) => onStep(item, direction)}
            />
          ))}
          {cards.length === 0 && (
            <li className="flex flex-1 items-center justify-center rounded-md border border-dashed border-line-strong px-2 py-4 text-center text-small text-ink-muted">
              Drop cards here
            </li>
          )}
        </ol>
      </SortableContext>
    </section>
  );
}

function Card({
  item,
  project,
  parent,
  done,
  placeholder,
  canLeft,
  canRight,
  busy,
  onEdit,
  onStep,
}: {
  item: WorkItem;
  project: Project;
  parent?: WorkItem;
  done: boolean;
  /** The card is being dragged: its overlay copy is what moves; this marks the spot. */
  placeholder: boolean;
  canLeft: boolean;
  canRight: boolean;
  /** A move is on its way to the API: no other move until it is in. */
  busy: boolean;
  onEdit: () => void;
  onStep: (direction: -1 | 1) => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: item.id, disabled: busy });

  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cx("group relative", placeholder && "opacity-40")}
    >
      {/* The card is the drag handle. A click (no movement) opens the item;
          the keyboard picks it up with space or enter, so editing by
          keyboard goes through the ✎ button beside it. */}
      <div
        {...attributes}
        {...listeners}
        aria-label={`${item.key}: ${item.title}`}
        data-card={item.id}
        onClick={onEdit}
        className="touch-none rounded-md"
      >
        <CardBody item={item} project={project} parent={parent} done={done} />
      </div>
      {/* Shown on hover and keyboard focus, always on touch screens. */}
      <span className="absolute right-1 bottom-1 flex gap-0.5 opacity-100 transition-opacity duration-[120ms] md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100">
        <StepButton label={`Edit ${item.key}`} disabled={false} onClick={onEdit}>
          ✎
        </StepButton>
        {canLeft && (
          <StepButton label={`Move ${item.key} to the previous column`} disabled={busy} onClick={() => onStep(-1)}>
            ←
          </StepButton>
        )}
        {canRight && (
          <StepButton label={`Move ${item.key} to the next column`} disabled={busy} onClick={() => onStep(1)}>
            →
          </StepButton>
        )}
      </span>
    </li>
  );
}

function CardBody({
  item,
  project,
  parent,
  done,
  lifted,
}: {
  item: WorkItem;
  project: Project;
  parent?: WorkItem;
  done: boolean;
  /** Shown in the drag overlay. */
  lifted?: boolean;
}) {
  return (
    <div
      className={cx(
        "flex cursor-grab flex-col gap-1.5 rounded-md border border-line bg-surface-raised p-3 pb-9",
        lifted && "cursor-grabbing shadow-lg ring-1 ring-line-strong",
      )}
    >
      {parent && (
        <span className="truncate text-small text-ink-muted" title={`${parent.key} · ${parent.title}`}>
          {parent.title}
        </span>
      )}
      <span className={cx("text-body wrap-break-word", done ? "text-ink-muted line-through" : "text-ink")}>
        {item.title}
      </span>
      <span className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-code text-ink-muted">{item.key}</span>
        {item.level !== LAST_LEVEL && (
          <span className="rounded-pill border border-line px-2 text-small text-ink-muted">{project.levels[item.level]}</span>
        )}
        {item.estimate !== null && <span className="font-mono text-code text-ink-muted">{formatPoints(item.estimate)}</span>}
      </span>
    </div>
  );
}

function StepButton({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string;
  disabled: boolean;
  onClick: () => void;
  children: string;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      onPointerDown={(e) => e.stopPropagation()}
      onKeyDown={(e) => e.stopPropagation()}
      className="flex size-7 items-center justify-center rounded-sm text-body text-ink-muted hover:bg-surface hover:text-ink disabled:cursor-not-allowed disabled:opacity-30"
    >
      <span aria-hidden>{children}</span>
    </button>
  );
}
