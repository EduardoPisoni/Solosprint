// The backlog as a tree, without React. Items come from the API in rank
// order; every list here keeps that order, so a parent's children are that
// order filtered, as the API reads them (ADR-0003, amendment 2026-12-04).
import type { Schemas } from "@/lib/api";

type WorkItem = Schemas["WorkItem"];

export const LAST_LEVEL = 3;

export type TreeNode = { item: WorkItem; children: TreeNode[] };

/** Roots, then children under their parent. An item whose parent is missing shows as a root. */
export function buildTree(items: readonly WorkItem[]): TreeNode[] {
  const nodes = new Map<string, TreeNode>(items.map((item) => [item.id, { item, children: [] }]));
  const roots: TreeNode[] = [];
  for (const item of items) {
    const node = nodes.get(item.id)!;
    const parent = item.parentId ? nodes.get(item.parentId) : undefined;
    (parent ? parent.children : roots).push(node);
  }
  return roots;
}

export type TreeRow = {
  item: WorkItem;
  depth: number;
  /** Items below this one, at any depth. */
  descendants: number;
  expanded: boolean;
  /** Neighbours among its siblings, for moving up and down. */
  previousSiblingId?: string;
  nextSiblingId?: string;
};

function countDescendants(node: TreeNode): number {
  return node.children.reduce((sum, child) => sum + 1 + countDescendants(child), 0);
}

/** The rows on screen, top to bottom: children of collapsed items are left out. */
export function visibleRows(roots: readonly TreeNode[], collapsed: ReadonlySet<string>): TreeRow[] {
  const rows: TreeRow[] = [];
  const walk = (siblings: readonly TreeNode[], depth: number) => {
    siblings.forEach((node, i) => {
      const expanded = !collapsed.has(node.item.id);
      rows.push({
        item: node.item,
        depth,
        descendants: countDescendants(node),
        expanded,
        previousSiblingId: siblings[i - 1]?.item.id,
        nextSiblingId: siblings[i + 1]?.item.id,
      });
      if (expanded) walk(node.children, depth + 1);
    });
  };
  walk(roots, 0);
  return rows;
}

/** Ids of items that have children, to collapse them all. */
export function parentIds(items: readonly WorkItem[]): Set<string> {
  return new Set(items.flatMap((item) => (item.parentId ? [item.parentId] : [])));
}

/**
 * Items that can be the parent of an item at `level`: higher in the
 * hierarchy and, for an existing item, outside its own subtree.
 */
export function eligibleParents(items: readonly WorkItem[], level: number, itemId?: string): WorkItem[] {
  return items.filter(
    (candidate) => candidate.level < level && candidate.id !== itemId && !(itemId && candidate.ancestors.includes(itemId)),
  );
}

/** The level a new child of `parent` starts at: the one right below it. */
export function childLevel(parent: WorkItem): number {
  return Math.min(parent.level + 1, LAST_LEVEL);
}

/**
 * Where a move up or down puts the item: right before the sibling above,
 * or right after the sibling below. The API fills in the other bound.
 */
export function movePosition(row: TreeRow, direction: "up" | "down"): Schemas["Position"] | null {
  if (direction === "up") return row.previousSiblingId ? { beforeId: row.previousSiblingId } : null;
  return row.nextSiblingId ? { afterId: row.nextSiblingId } : null;
}
