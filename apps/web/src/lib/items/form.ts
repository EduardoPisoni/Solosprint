// The work item form, without React: values as the inputs hold them
// (strings), the checks the API also makes, and the request bodies.
import type { Schemas } from "@/lib/api";

type WorkItem = Schemas["WorkItem"];

export const MAX_TITLE = 200;
export const MAX_DESCRIPTION = 10_000;

export type ItemFormValues = {
  level: number;
  title: string;
  description: string;
  /** Empty for no estimate. */
  estimate: string;
  /** Empty for no parent. */
  parentId: string;
  /** Empty for the project's first to-do column (create only). */
  columnId: string;
  /** Empty for the backlog. */
  sprintId: string;
};

export type ItemFormErrors = Record<string, string>;

export function newItemForm(level: number, parentId = "", sprintId = ""): ItemFormValues {
  return { level, title: "", description: "", estimate: "", parentId, columnId: "", sprintId };
}

export function itemFormFrom(item: WorkItem): ItemFormValues {
  return {
    level: item.level,
    title: item.title,
    description: item.description,
    estimate: item.estimate === null ? "" : String(item.estimate),
    parentId: item.parentId ?? "",
    columnId: item.columnId,
    sprintId: item.sprintId ?? "",
  };
}

/** The estimate as the API wants it: a non-negative number, null for none, undefined if invalid. */
export function parseEstimate(raw: string): number | null | undefined {
  const text = raw.trim().replace(",", ".");
  if (!text) return null;
  const value = Number(text);
  return Number.isFinite(value) && value >= 0 ? value : undefined;
}

export function validateItemForm(values: ItemFormValues): ItemFormErrors {
  const errors: ItemFormErrors = {};
  const title = values.title.trim();
  if (!title) errors.title = "is required";
  else if (title.length > MAX_TITLE) errors.title = `must be at most ${MAX_TITLE} characters`;
  if (values.description.length > MAX_DESCRIPTION) {
    errors.description = `must be at most ${MAX_DESCRIPTION} characters`;
  }
  if (parseEstimate(values.estimate) === undefined) errors.estimate = "must be a number of 0 or more";
  return errors;
}

export function createItemBody(values: ItemFormValues): Schemas["CreateItem"] {
  const body: Schemas["CreateItem"] = { level: values.level, title: values.title.trim() };
  if (values.description.trim()) body.description = values.description;
  const estimate = parseEstimate(values.estimate);
  if (typeof estimate === "number") body.estimate = estimate;
  if (values.parentId) body.parentId = values.parentId;
  if (values.columnId) body.columnId = values.columnId;
  if (values.sprintId) body.sprintId = values.sprintId;
  return body;
}

/** Only the fields that changed, or null when nothing did. */
export function updateItemBody(item: WorkItem, values: ItemFormValues): Schemas["UpdateItem"] | null {
  const body: Schemas["UpdateItem"] = {};
  const title = values.title.trim();
  if (title !== item.title) body.title = title;
  if (values.description !== item.description) body.description = values.description;
  const estimate = parseEstimate(values.estimate);
  if (estimate !== undefined && estimate !== item.estimate) body.estimate = estimate;
  const parentId = values.parentId || null;
  if (parentId !== item.parentId) body.parentId = parentId;
  if (values.columnId && values.columnId !== item.columnId) body.columnId = values.columnId;
  const sprintId = values.sprintId || null;
  if (sprintId !== item.sprintId) body.sprintId = sprintId;
  return Object.keys(body).length > 0 ? body : null;
}
