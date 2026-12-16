// The custom fields form, without React: drafts from a project, checks
// that mirror the API's (apps/api/internal/board/fields.go), and the PATCH
// that saves them.
import type { Schemas } from "@/lib/api";

type Project = Schemas["Project"];
type Field = Schemas["Field"];
export type FieldType = Schemas["FieldType"];

export const MAX_FIELDS = 20;
export const MAX_FIELD_OPTIONS = 50;
export const MAX_FIELD_NAME = 40;

export const FIELD_TYPES: readonly FieldType[] = ["text", "number", "date", "select", "checkbox"];

export const fieldTypeLabel: Record<FieldType, string> = {
  text: "Text",
  number: "Number",
  date: "Date",
  select: "Select",
  checkbox: "Checkbox",
};

/** An option being edited. `key` identifies the row; `id` is missing until the API gives one. */
export type OptionDraft = { key: string; id?: string; name: string };

/** A field being edited. `levels` always lists the levels that have it, even when that is all of them. */
export type FieldDraft = {
  key: string;
  id?: string;
  name: string;
  type: FieldType;
  levels: number[];
  options: OptionDraft[];
};

export function fieldDraftsFrom(project: Project): FieldDraft[] {
  return project.fields.map((f) => ({
    key: f.id,
    id: f.id,
    name: f.name,
    type: f.type,
    levels: f.levels ? [...f.levels] : project.levels.map((_, level) => level),
    options: (f.options ?? []).map((o) => ({ key: o.id, id: o.id, name: o.name })),
  }));
}

/** A field with nothing filled in, on every level. `key` must be new to the form. */
export function newFieldDraft(key: string, levelCount: number): FieldDraft {
  return { key, name: "", type: "text", levels: Array.from({ length: levelCount }, (_, i) => i), options: [] };
}

/** The list with the entry at `index` one place up (-1) or down (1); unchanged at the ends. */
export function moveEntry<T>(list: readonly T[], index: number, by: -1 | 1): T[] {
  const out = [...list];
  const to = index + by;
  if (to < 0 || to >= out.length) return out;
  [out[index], out[to]] = [out[to], out[index]];
  return out;
}

/** Errors keyed like the API's: fields[0].name, fields[0].options[1].name... */
export function validateFieldDrafts(drafts: readonly FieldDraft[]): Record<string, string> {
  const errors: Record<string, string> = {};
  if (drafts.length > MAX_FIELDS) errors.fields = `must have at most ${MAX_FIELDS} fields`;

  checkNames(errors, drafts, (i) => `fields[${i}].name`, "field");
  drafts.forEach((f, i) => {
    if (f.levels.length === 0) errors[`fields[${i}].levels`] = "must name at least one level";
    if (f.type !== "select") return;
    if (f.options.length === 0 || f.options.length > MAX_FIELD_OPTIONS) {
      errors[`fields[${i}].options`] = `must have between 1 and ${MAX_FIELD_OPTIONS} options`;
    }
    checkNames(errors, f.options, (j) => `fields[${i}].options[${j}].name`, "option");
  });
  return errors;
}

function checkNames(
  errors: Record<string, string>,
  list: ReadonlyArray<{ name: string }>,
  path: (i: number) => string,
  what: string,
) {
  const seen = new Set<string>();
  list.forEach((entry, i) => {
    const name = entry.name.trim();
    if (!name) {
      errors[path(i)] = "is required";
      return;
    }
    if ([...name].length > MAX_FIELD_NAME) errors[path(i)] = `must be at most ${MAX_FIELD_NAME} characters`;
    else if (seen.has(name.toLowerCase())) errors[path(i)] = `is already used by another ${what}`;
    seen.add(name.toLowerCase());
  });
}

function toInput(draft: FieldDraft, levelCount: number): Schemas["FieldInput"] {
  return {
    ...(draft.id && { id: draft.id }),
    name: draft.name.trim(),
    type: draft.type,
    ...(draft.levels.length < levelCount && { levels: [...draft.levels].sort((a, b) => a - b) }),
    ...(draft.type === "select" && {
      options: draft.options.map((o) => ({ ...(o.id && { id: o.id }), name: o.name.trim() })),
    }),
  };
}

/** The full field list, as the API takes it, or null when nothing changed. */
export function updateFieldsBody(project: Project, drafts: readonly FieldDraft[]): Schemas["UpdateProject"] | null {
  const input = (list: readonly FieldDraft[]) => list.map((d) => toInput(d, project.levels.length));
  const fields = input(drafts);
  return JSON.stringify(fields) === JSON.stringify(input(fieldDraftsFrom(project))) ? null : { fields };
}

/**
 * Names of the saved fields and options the drafts leave out. Saving hides
 * their values on every item, so the form says so first.
 */
export function removedNames(project: Project, drafts: readonly FieldDraft[]): string[] {
  const names: string[] = [];
  for (const field of project.fields) {
    const draft = drafts.find((d) => d.id === field.id);
    if (!draft) {
      names.push(field.name);
      continue;
    }
    for (const option of field.options ?? []) {
      if (!draft.options.some((o) => o.id === option.id)) names.push(`${field.name}: ${option.name}`);
    }
  }
  return names;
}

/** Which levels have the field, by name: "Every level" or "Deliverable, Task". */
export function fieldLevelsLabel(field: Pick<Field, "levels">, levels: readonly string[]): string {
  if (!field.levels || field.levels.length === levels.length) return "Every level";
  return field.levels.map((l) => levels[l]).join(", ");
}

/** The custom fields an item at `level` has, in form order. */
export function fieldsOnLevel(project: Pick<Project, "fields">, level: number): Field[] {
  return project.fields.filter((f) => !f.levels || f.levels.includes(level));
}
