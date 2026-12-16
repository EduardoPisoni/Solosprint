"use client";

import { useId, useRef, useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Button, Dialog, ErrorNotice, Field, Input, Select } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  FIELD_TYPES,
  MAX_FIELDS,
  MAX_FIELD_NAME,
  MAX_FIELD_OPTIONS,
  fieldDraftsFrom,
  fieldTypeLabel,
  moveEntry,
  newFieldDraft,
  projectKeys,
  removedNames,
  updateFieldsBody,
  useUpdateProject,
  validateFieldDrafts,
  type FieldDraft,
  type FieldType,
} from "@/lib/projects";

type Project = Schemas["Project"];

/** "is required" from the form or the API, as a sentence: "Name is required". */
function said(subject: string, error?: string): string | undefined {
  return error && `${subject} ${error}`;
}

/** Edits the project's custom fields: add, rename, reorder, remove. */
export function FieldsDialog({ open, onClose, project }: { open: boolean; onClose: () => void; project: Project }) {
  const formId = useId();
  const [pending, setPending] = useState(false);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Custom fields"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form={formId} pending={pending}>
            Save
          </Button>
        </>
      }
    >
      {/* Remount on each opening, and when the project changes underneath, so the form starts from fresh data. */}
      {open && (
        <FieldsForm
          key={`${project.id}:${project.version}`}
          id={formId}
          project={project}
          onDone={onClose}
          onPendingChange={setPending}
        />
      )}
    </Dialog>
  );
}

/** `moved` says rows changed place, so errors keyed by position no longer fit. */
type ChangeOptions = { moved?: boolean };

function FieldsForm({
  id,
  project,
  onDone,
  onPendingChange,
}: {
  id: string;
  project: Project;
  onDone: () => void;
  onPendingChange: (pending: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const update = useUpdateProject();
  const [drafts, setDrafts] = useState<FieldDraft[]>(() => fieldDraftsFrom(project));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState<unknown>(null);
  const nextKey = useRef(0);
  const newKey = () => `new-${nextKey.current++}`;

  function change(next: FieldDraft[], { moved = false }: ChangeOptions = {}) {
    setDrafts(next);
    if (moved) setErrors({});
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFailure(null);
    const found = validateFieldDrafts(drafts);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const body = updateFieldsBody(project, drafts);
    if (!body) return onDone();
    onPendingChange(true);
    try {
      await update.mutateAsync({ project, body });
      onDone();
    } catch (error) {
      if (error instanceof ApiError && error.status === 422 && Object.keys(error.fieldErrors).length > 0) {
        setErrors(error.fieldErrors);
      } else {
        setFailure(error);
      }
    } finally {
      onPendingChange(false);
    }
  }

  const stale = failure instanceof ApiError && failure.isStale;
  const removed = removedNames(project, drafts);
  // Errors with no input of their own, such as an id the API refused.
  const shown = /^fields\[\d+\]\.(name|type|levels|options(\[\d+\]\.name)?)$/;
  const other = Object.entries(errors).filter(([k]) => !shown.test(k));

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              <Button size="sm" onClick={() => queryClient.invalidateQueries({ queryKey: projectKeys.all })}>
                Reload
              </Button>
            )
          }
        />
      )}
      {other.length > 0 && (
        <p className="text-small text-danger">{other.map(([k, msg]) => `${k} ${msg}`).join("; ")}</p>
      )}

      <p className="text-small text-ink-muted">
        Items show these fields in this order. A saved field keeps its type; to change it, remove the field and add a
        new one.
      </p>

      {drafts.length > 0 && (
        <ol className="flex flex-col gap-4">
          {drafts.map((draft, i) => (
            <li key={draft.key}>
              <FieldEditor
                draft={draft}
                index={i}
                count={drafts.length}
                levels={project.levels}
                errors={errors}
                newKey={newKey}
                onChange={(patch, options) =>
                  change(
                    drafts.map((d, j) => (j === i ? { ...d, ...patch } : d)),
                    options,
                  )
                }
                onMove={(by) => change(moveEntry(drafts, i, by), { moved: true })}
                onRemove={() =>
                  change(
                    drafts.filter((_, j) => j !== i),
                    { moved: true },
                  )
                }
              />
            </li>
          ))}
        </ol>
      )}

      <Button
        size="sm"
        className="self-start"
        disabled={drafts.length >= MAX_FIELDS}
        onClick={() => change([...drafts, newFieldDraft(newKey(), project.levels.length)])}
      >
        Add field
      </Button>

      {removed.length > 0 && (
        <p role="status" className="text-small text-danger">
          Saving removes {removed.join(", ")}, and the values items have for {removed.length === 1 ? "it" : "them"}.
        </p>
      )}
    </form>
  );
}

function FieldEditor({
  draft,
  index,
  count,
  levels,
  errors,
  newKey,
  onChange,
  onMove,
  onRemove,
}: {
  draft: FieldDraft;
  index: number;
  count: number;
  levels: readonly string[];
  errors: Record<string, string>;
  newKey: () => string;
  onChange: (patch: Partial<FieldDraft>, options?: ChangeOptions) => void;
  onMove: (by: -1 | 1) => void;
  onRemove: () => void;
}) {
  const path = `fields[${index}]`;
  const name = draft.name.trim() || `field ${index + 1}`;

  function onTypeChange(type: FieldType) {
    // A select needs an option, so it starts with a row to fill in.
    const options = type === "select" && draft.options.length === 0 ? [{ key: newKey(), name: "" }] : draft.options;
    onChange({ type, options });
  }

  return (
    <fieldset className="flex min-w-0 flex-col gap-3 rounded-md border border-line p-4">
      <legend className="sr-only">{name}</legend>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1fr_9rem]">
        <Field label="Name" error={said("Name", errors[`${path}.name`])}>
          {(p) => (
            <Input
              {...p}
              autoFocus={!draft.id}
              value={draft.name}
              maxLength={MAX_FIELD_NAME}
              placeholder="Due date"
              onChange={(e) => onChange({ name: e.target.value })}
            />
          )}
        </Field>
        <Field label="Type" error={said("Type", errors[`${path}.type`])}>
          {(p) => (
            <Select
              {...p}
              value={draft.type}
              disabled={draft.id !== undefined}
              onChange={(e) => onTypeChange(e.target.value as FieldType)}
            >
              {FIELD_TYPES.map((type) => (
                <option key={type} value={type}>
                  {fieldTypeLabel[type]}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      {draft.type === "select" && (
        <fieldset className="flex min-w-0 flex-col gap-2">
          <legend className="mb-1 text-label text-ink">Options</legend>
          <ol className="flex flex-col gap-2">
            {draft.options.map((option, j) => {
              const error = said("Option", errors[`${path}.options[${j}].name`]);
              const errorId = `${draft.key}-${option.key}-error`;
              return (
                <li key={option.key} className="flex flex-col gap-1">
                  <div className="flex items-center gap-2">
                    <Input
                      aria-label={`Option ${j + 1} of ${name}`}
                      aria-invalid={error ? true : undefined}
                      aria-describedby={error ? errorId : undefined}
                      value={option.name}
                      maxLength={MAX_FIELD_NAME}
                      onChange={(e) =>
                        onChange({
                          options: draft.options.map((o, k) => (k === j ? { ...o, name: e.target.value } : o)),
                        })
                      }
                    />
                    <RowActions
                      label={option.name.trim() || `option ${j + 1}`}
                      index={j}
                      count={draft.options.length}
                      onMove={(by) => onChange({ options: moveEntry(draft.options, j, by) }, { moved: true })}
                      onRemove={() => onChange({ options: draft.options.filter((_, k) => k !== j) }, { moved: true })}
                    />
                  </div>
                  {error && (
                    <p id={errorId} className="text-small text-danger">
                      {error}
                    </p>
                  )}
                </li>
              );
            })}
          </ol>
          {errors[`${path}.options`] && (
            <p className="text-small text-danger">{said("Options", errors[`${path}.options`])}</p>
          )}
          <Button
            size="sm"
            variant="ghost"
            className="self-start"
            disabled={draft.options.length >= MAX_FIELD_OPTIONS}
            onClick={() => onChange({ options: [...draft.options, { key: newKey(), name: "" }] })}
          >
            Add option
          </Button>
        </fieldset>
      )}

      <fieldset className="flex min-w-0 flex-col gap-1">
        <legend className="mb-1 text-label text-ink">Levels</legend>
        <div className="flex flex-wrap gap-x-4 gap-y-2">
          {levels.map((level, l) => (
            <label key={l} className="flex cursor-pointer items-center gap-2 text-body text-ink">
              <input
                type="checkbox"
                checked={draft.levels.includes(l)}
                onChange={(e) =>
                  onChange({ levels: e.target.checked ? [...draft.levels, l] : draft.levels.filter((x) => x !== l) })
                }
                className="size-4 accent-brand"
              />
              {level}
            </label>
          ))}
        </div>
        {errors[`${path}.levels`] && (
          <p className="text-small text-danger">{said("Levels", errors[`${path}.levels`])}</p>
        )}
      </fieldset>

      <div className="flex justify-end">
        <RowActions label={name} index={index} count={count} onMove={onMove} onRemove={onRemove} />
      </div>
    </fieldset>
  );
}

/** Move up, move down and remove, for a field or an option. */
function RowActions({
  label,
  index,
  count,
  onMove,
  onRemove,
}: {
  label: string;
  index: number;
  count: number;
  onMove: (by: -1 | 1) => void;
  onRemove: () => void;
}) {
  return (
    <span className="flex shrink-0 items-center">
      <Button size="sm" variant="ghost" aria-label={`Move ${label} up`} disabled={index === 0} onClick={() => onMove(-1)}>
        ↑
      </Button>
      <Button
        size="sm"
        variant="ghost"
        aria-label={`Move ${label} down`}
        disabled={index === count - 1}
        onClick={() => onMove(1)}
      >
        ↓
      </Button>
      <Button size="sm" variant="ghost" aria-label={`Remove ${label}`} onClick={onRemove}>
        Remove
      </Button>
    </span>
  );
}
