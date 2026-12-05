// The project form, without React: defaults, client-side checks that mirror
// the API's (apps/api/internal/board/validate.go), and the request bodies.
// The API stays the authority: its 422 field errors land in the same shape.
import type { Schemas } from "@/lib/api";

export const LEVEL_COUNT = 4;
export const MAX_NAME = 100;
export const MAX_LEVEL_NAME = 40;

/** Ready-made level labels. The first is the API's default. */
export const LEVEL_PRESETS: ReadonlyArray<{ label: string; levels: readonly string[] }> = [
  { label: "Agile", levels: ["Epic", "Feature", "PBI", "Task"] },
  { label: "Personal", levels: ["Goal", "Project", "Deliverable", "Task"] },
];

export type ProjectFormValues = {
  key: string;
  name: string;
  levels: string[];
};

/** Field errors keyed like the API's: key, name, levels, levels[0]... */
export type FormErrors = Record<string, string>;

export function emptyProjectForm(): ProjectFormValues {
  return { key: "", name: "", levels: [...LEVEL_PRESETS[0].levels] };
}

export function projectFormFrom(project: Schemas["Project"]): ProjectFormValues {
  return { key: project.key, name: project.name, levels: [...project.levels] };
}

/** What the API will store: letters only, upper case. */
export function normalizeKey(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z]/g, "");
}

/**
 * A key suggested from a name, until the user types one: the initials of a
 * multi-word name, or the start of a single word. "Personal goals 2027" → PG.
 */
export function suggestKey(name: string): string {
  const words = name.split(/\s+/).map(normalizeKey).filter(Boolean);
  if (words.length === 0) return "";
  const key = words.length === 1 ? words[0].slice(0, 4) : words.map((w) => w[0]).join("").slice(0, 10);
  return key.length >= 2 ? key : "";
}

export function validateProjectForm(values: ProjectFormValues, mode: "create" | "edit"): FormErrors {
  const errors: FormErrors = {};

  if (mode === "create" && !/^[A-Z]{2,10}$/.test(normalizeKey(values.key))) {
    errors.key = "must be 2 to 10 letters";
  }

  const name = values.name.trim();
  if (!name) errors.name = "is required";
  else if (name.length > MAX_NAME) errors.name = `must be at most ${MAX_NAME} characters`;

  values.levels.forEach((level, i) => {
    const label = level.trim();
    if (!label) errors[`levels[${i}]`] = "is required";
    else if (label.length > MAX_LEVEL_NAME) errors[`levels[${i}]`] = `must be at most ${MAX_LEVEL_NAME} characters`;
  });

  return errors;
}

export function createProjectBody(values: ProjectFormValues): Schemas["CreateProject"] {
  return {
    key: normalizeKey(values.key),
    name: values.name.trim(),
    levels: values.levels.map((l) => l.trim()),
  };
}

/** Only the fields that changed, or null when nothing did. */
export function updateProjectBody(
  project: Schemas["Project"],
  values: ProjectFormValues,
): Schemas["UpdateProject"] | null {
  const body: Schemas["UpdateProject"] = {};
  const name = values.name.trim();
  const levels = values.levels.map((l) => l.trim());
  if (name !== project.name) body.name = name;
  if (levels.some((l, i) => l !== project.levels[i])) body.levels = levels;
  return Object.keys(body).length > 0 ? body : null;
}
