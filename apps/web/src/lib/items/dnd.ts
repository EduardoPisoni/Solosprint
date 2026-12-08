// Drag and drop in the backlog tree, without React. The tree is shown as a
// flat list of rows; a drag moves a row up or down that list and, by its
// horizontal offset, in or out a level. These functions turn where the row
// was dropped into the item's new parent and its neighbours among its new
// siblings, which is what the API's PATCH takes.
import type { Schemas } from "@/lib/api";
import type { TreeRow } from "./tree";

type WorkItem = Schemas["WorkItem"];

export type DropProjection = {
  /** Depth the row would be shown at. */
  depth: number;
  /** New parent, null for a root. */
  parentId: string | null;
  /** Sibling the item goes right after, if any. */
  afterId?: string;
  /** Sibling the item goes right before, if any. */
  beforeId?: string;
};

/** The rows a drag moves through: the dragged item's own subtree travels with it. */
export function rowsWhileDragging(rows: readonly TreeRow[], activeId: string): TreeRow[] {
  return rows.filter((row) => !row.item.ancestors.includes(activeId));
}

function moveIndex<T>(list: readonly T[], from: number, to: number): T[] {
  const next = [...list];
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved);
  return next;
}

/**
 * Where a row dropped over `overId`, dragged `offsetX` pixels sideways,
 * ends up. `rows` are the rows while dragging (see {@link rowsWhileDragging}).
 * The depth follows the pointer but stays where the tree allows it, and a
 * parent is always at a higher level than the item: when the depth the
 * pointer asks for would break that, the nearest depth that does not wins.
 * `lastChildOf` finds a parent's last child when its children are hidden
 * (collapsed), so the item lands at the end of them.
 */
export function projectDrop(
  rows: readonly TreeRow[],
  activeId: string,
  overId: string,
  offsetX: number,
  indentWidth: number,
  lastChildOf: (parentId: string) => string | undefined = () => undefined,
): DropProjection | null {
  const activeIndex = rows.findIndex((r) => r.item.id === activeId);
  const overIndex = rows.findIndex((r) => r.item.id === overId);
  if (activeIndex < 0 || overIndex < 0) return null;

  const moved = moveIndex(rows, activeIndex, overIndex);
  const active = moved[overIndex];
  const previous = moved[overIndex - 1];
  const next = moved[overIndex + 1];

  const maxDepth = previous ? previous.depth + 1 : 0;
  const minDepth = next ? Math.min(next.depth, maxDepth) : 0;
  const wanted = Math.min(Math.max(active.depth + Math.round(offsetX / indentWidth), minDepth), maxDepth);

  /** The row the item would hang from at `depth`: the nearest one above, one level up. */
  const parentAt = (depth: number): TreeRow | null => {
    if (depth === 0) return null;
    for (let i = overIndex - 1; i >= 0; i--) {
      if (moved[i].depth === depth - 1) return moved[i];
    }
    return null;
  };
  const fits = (depth: number) => {
    const parent = parentAt(depth);
    return depth === 0 || (parent !== null && parent.item.level < active.item.level);
  };

  // Try the wanted depth, then shallower ones (a root always fits), then deeper.
  const candidates = [
    ...Array.from({ length: wanted + 1 }, (_, i) => wanted - i),
    ...Array.from({ length: maxDepth - wanted }, (_, i) => wanted + 1 + i),
  ];
  const depth = candidates.find(fits) ?? 0;
  const parent = parentAt(depth);

  // Siblings are the rows at the same depth, up to the parent above and the
  // end of the parent's children below.
  let afterId: string | undefined;
  for (let i = overIndex - 1; i >= 0 && moved[i].depth >= depth; i--) {
    if (moved[i].depth === depth) {
      afterId = moved[i].item.id;
      break;
    }
  }
  let beforeId: string | undefined;
  for (let i = overIndex + 1; i < moved.length && moved[i].depth >= depth; i++) {
    if (moved[i].depth === depth) {
      beforeId = moved[i].item.id;
      break;
    }
  }
  if (!afterId && !beforeId && parent && !parent.expanded) {
    const last = lastChildOf(parent.item.id);
    if (last && last !== activeId) afterId = last;
  }

  return { depth, parentId: parent?.item.id ?? null, afterId, beforeId };
}

/**
 * The PATCH body for a drop, or null when the item would stay where it is.
 * The parent is sent only when it changes.
 */
export function dropBody(
  item: WorkItem,
  projection: DropProjection,
  current: Pick<TreeRow, "previousSiblingId" | "nextSiblingId">,
): Schemas["UpdateItem"] | null {
  const reparent = projection.parentId !== item.parentId;
  const sameSpot =
    !reparent &&
    projection.afterId === current.previousSiblingId &&
    projection.beforeId === current.nextSiblingId;
  if (sameSpot) return null;

  const body: Schemas["UpdateItem"] = {};
  if (reparent) body.parentId = projection.parentId;
  if (projection.afterId || projection.beforeId) {
    body.position = {
      ...(projection.afterId && { afterId: projection.afterId }),
      ...(projection.beforeId && { beforeId: projection.beforeId }),
    };
  }
  return Object.keys(body).length > 0 ? body : null;
}

/**
 * The items as they will be after a move, to show it before the API
 * answers. The list order stands in for rank order: the item goes right
 * after `afterId` or right before `beforeId`, and a new parent rewrites the
 * ancestors of the item and its subtree, as the API does; a new column or
 * sprint is set on the item. The next read
 * replaces this with the real ranks and versions.
 */
export function applyMove(items: readonly WorkItem[], itemId: string, body: Schemas["UpdateItem"]): WorkItem[] {
  const item = items.find((i) => i.id === itemId);
  if (!item) return [...items];

  let list = [...items];
  if (body.parentId !== undefined) {
    const parent = body.parentId ? items.find((i) => i.id === body.parentId) : undefined;
    const ancestors = parent ? [...parent.ancestors, parent.id] : [];
    list = list.map((i) => {
      if (i.id === itemId) return { ...i, parentId: body.parentId ?? null, ancestors };
      const at = i.ancestors.indexOf(itemId);
      return at < 0 ? i : { ...i, ancestors: [...ancestors, ...i.ancestors.slice(at)] };
    });
  }

  if (body.columnId !== undefined || body.sprintId !== undefined) {
    list = list.map((i) =>
      i.id !== itemId
        ? i
        : {
            ...i,
            ...(body.columnId !== undefined && { columnId: body.columnId }),
            ...(body.sprintId !== undefined && { sprintId: body.sprintId }),
          },
    );
  }

  const position = body.position;
  if (position) {
    const moved = list.find((i) => i.id === itemId)!;
    list = list.filter((i) => i.id !== itemId);
    const anchor = position.afterId ?? position.beforeId!;
    const at = list.findIndex((i) => i.id === anchor);
    list.splice(position.afterId ? at + 1 : Math.max(at, 0), 0, moved);
  }
  return list;
}
