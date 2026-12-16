// Custom field values in the item form, without React. Inputs hold
// strings: a checkbox is "true" or "", a select holds an option id, and ""
// always means no value.
import type { Schemas } from "@/lib/api";
import { isValidDate } from "@/lib/sprints/dates";

type Field = Schemas["Field"];
type FieldValue = Schemas["FieldValue"];

export const MAX_FIELD_TEXT = 500;

/** Values as the inputs hold them, by field id. A missing key is an empty input. */
export type FieldInputs = Record<string, string>;

/** Where a field's error sits in the API's answer and in the form. */
export const fieldErrorKey = (fieldId: string) => `fields.${fieldId}`;

export function fieldInputsFrom(values: Record<string, FieldValue>): FieldInputs {
  // An unchecked box and one never touched look the same.
  return Object.fromEntries(Object.entries(values).map(([id, v]) => [id, v === false ? "" : String(v)]));
}

/** The input as the API wants it: null for no value, undefined if invalid. */
export function parseFieldInput(field: Field, raw: string): FieldValue | null | undefined {
  if (field.type === "checkbox") return raw === "true";
  const text = raw.trim();
  if (!text) return null;
  switch (field.type) {
    case "number": {
      const value = Number(text.replace(",", "."));
      return Number.isFinite(value) ? value : undefined;
    }
    case "date":
      return isValidDate(text) ? text : undefined;
    case "text":
      return [...text].length <= MAX_FIELD_TEXT ? text : undefined;
    case "select":
      return text;
  }
}

const invalid: Record<Schemas["FieldType"], string> = {
  text: `must be at most ${MAX_FIELD_TEXT} characters`,
  number: "must be a number",
  date: "must be a date",
  select: "is not an option of this field",
  checkbox: "must be true or false",
};

/** Errors of the given fields, keyed like the API's. */
export function validateFieldInputs(fields: readonly Field[], inputs: FieldInputs): Record<string, string> {
  const errors: Record<string, string> = {};
  for (const f of fields) {
    if (parseFieldInput(f, inputs[f.id] ?? "") === undefined) errors[fieldErrorKey(f.id)] = invalid[f.type];
  }
  return errors;
}

/** The values a new item starts with, or undefined when none is filled in. */
export function newFieldValues(
  fields: readonly Field[],
  inputs: FieldInputs,
): Record<string, FieldValue> | undefined {
  const values: Record<string, FieldValue> = {};
  for (const f of fields) {
    const value = parseFieldInput(f, inputs[f.id] ?? "");
    // An unchecked box on a new item is one nobody touched.
    if (value !== null && value !== undefined && value !== false) values[f.id] = value;
  }
  return Object.keys(values).length > 0 ? values : undefined;
}

/** The merge patch from the saved values to the inputs, or undefined when nothing changed. */
export function changedFieldValues(
  fields: readonly Field[],
  saved: Record<string, FieldValue>,
  inputs: FieldInputs,
): Record<string, FieldValue | null> | undefined {
  const before = fieldInputsFrom(saved);
  const patch: Record<string, FieldValue | null> = {};
  for (const f of fields) {
    const value = parseFieldInput(f, inputs[f.id] ?? "");
    if (value === undefined || value === parseFieldInput(f, before[f.id] ?? "")) continue;
    patch[f.id] = value;
  }
  return Object.keys(patch).length > 0 ? patch : undefined;
}
