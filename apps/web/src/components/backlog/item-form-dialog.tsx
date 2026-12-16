"use client";

import { useId, useState, type FormEvent } from "react";
import { HistoryList } from "@/components/history/history-list";
import { Button, Dialog, ErrorNotice, Field, Input, Select, Textarea } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  MAX_DESCRIPTION,
  childLevel,
  MAX_TITLE,
  createItemBody,
  eligibleParents,
  fieldErrorKey,
  itemFormFrom,
  newItemForm,
  updateItemBody,
  useCreateItem,
  useReloadItems,
  useUpdateItem,
  validateItemForm,
  type ItemFormErrors,
  type ItemFormValues,
} from "@/lib/items";
import { categoryLabel, fieldsOnLevel } from "@/lib/projects";
import { formatRange, sprintStatus, statusLabel } from "@/lib/sprints";
import { CustomFieldInput } from "./custom-field-input";

type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];
type Sprint = Schemas["Sprint"];

/**
 * What the dialog is for: a new item (maybe under a parent, and with a
 * starting level, column or sprint, as on the board), or editing one.
 */
export type ItemDialogTarget =
  | { mode: "create"; parent?: WorkItem; level?: number; columnId?: string; sprintId?: string }
  | { mode: "edit"; item: WorkItem };

/** "is required" from the form or the API, as a sentence: "Title is required". */
function said(subject: string, error?: string): string | undefined {
  return error && `${subject} ${error}`;
}

export function ItemFormDialog({
  project,
  items,
  sprints,
  today,
  target,
  onClose,
}: {
  project: Project;
  items: readonly WorkItem[];
  /** The project's sprints, ordered by start date. */
  sprints: readonly Sprint[];
  /** The user's day, to leave finished sprints out; null shows them all. */
  today: string | null;
  /** Null keeps the dialog closed. */
  target: ItemDialogTarget | null;
  onClose: () => void;
}) {
  const formId = useId();
  const [pending, setPending] = useState(false);
  const editing = target?.mode === "edit" ? target.item : undefined;

  return (
    <Dialog
      open={target !== null}
      onClose={onClose}
      title={
        editing
          ? `Edit ${editing.key}`
          : target?.mode === "create" && target.parent
            ? `Add under ${target.parent.key}`
            : "New item"
      }
      after={editing && <ItemHistory project={project} item={editing} items={items} sprints={sprints} />}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form={formId} pending={pending}>
            {editing ? "Save" : "Add item"}
          </Button>
        </>
      }
    >
      {/* Remount on each opening, and when the item changes underneath, so the form starts from fresh data. */}
      {target && (
        <ItemForm
          key={editing ? `${editing.id}:${editing.version}` : `new:${target.mode === "create" ? (target.parent?.id ?? "") : ""}`}
          id={formId}
          project={project}
          items={items}
          sprints={sprints}
          today={today}
          target={target}
          onDone={onClose}
          onPendingChange={setPending}
        />
      )}
    </Dialog>
  );
}

/** The item's history, loaded when opened. */
function ItemHistory({
  project,
  item,
  items,
  sprints,
}: {
  project: Project;
  item: WorkItem;
  items: readonly WorkItem[];
  sprints: readonly Sprint[];
}) {
  const [open, setOpen] = useState(false);
  return (
    <details
      className="border-t border-line pt-4"
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary className="w-fit cursor-pointer rounded-sm text-label text-ink">History</summary>
      {open && (
        <div className="max-h-72 overflow-y-auto pt-2">
          <HistoryList
            context={{ project, items, sprints }}
            entityId={item.id}
            emptyTitle="No history yet"
          />
        </div>
      )}
    </details>
  );
}

function defaultLevel(target: ItemDialogTarget | null): number {
  if (!target) return 0;
  if (target.mode === "edit") return target.item.level;
  if (target.level !== undefined) return target.level;
  return target.parent ? childLevel(target.parent) : 0;
}

function ItemForm({
  id,
  project,
  items,
  sprints,
  today,
  target,
  onDone,
  onPendingChange,
}: {
  id: string;
  project: Project;
  items: readonly WorkItem[];
  sprints: readonly Sprint[];
  today: string | null;
  target: ItemDialogTarget;
  onDone: () => void;
  onPendingChange: (pending: boolean) => void;
}) {
  const item = target.mode === "edit" ? target.item : undefined;
  const create = useCreateItem(project.id);
  const update = useUpdateItem(project.id);
  const reload = useReloadItems(project.id);

  const [values, setValues] = useState<ItemFormValues>(() =>
    item
      ? itemFormFrom(item)
      : target.mode === "create"
        ? {
            ...newItemForm(defaultLevel(target), target.parent?.id ?? "", target.sprintId ?? ""),
            columnId: target.columnId ?? "",
          }
        : newItemForm(0),
  );
  const [errors, setErrors] = useState<ItemFormErrors>({});
  const [failure, setFailure] = useState<unknown>(null);

  const parents = eligibleParents(items, values.level, item?.id);
  // Work goes into sprints that are not over; the item's own sprint stays listed.
  const sprintChoices = sprints.filter(
    (s) => !today || sprintStatus(s, today) !== "finished" || s.id === item?.sprintId,
  );
  // A level above the parent's is the only rule for a new item's level.
  const parentLevel = items.find((i) => i.id === values.parentId)?.level ?? -1;

  // The custom fields of the chosen level. Inputs of other levels keep what
  // was typed, in case the level changes back, but are not sent.
  const customFields = fieldsOnLevel(project, values.level);

  function set<K extends keyof ItemFormValues>(field: K, value: ItemFormValues[K]) {
    setValues((v) => ({ ...v, [field]: value }));
  }

  function onLevelChange(level: number) {
    // A parent must sit higher than the item: drop one that no longer does.
    setValues((v) => ({ ...v, level, parentId: parentLevel < level ? v.parentId : "" }));
  }

  function handleFailure(error: unknown) {
    if (error instanceof ApiError && error.status === 422 && Object.keys(error.fieldErrors).length > 0) {
      setErrors(error.fieldErrors);
    } else {
      setFailure(error);
    }
  }

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFailure(null);
    const found = validateItemForm(values, customFields);
    // A half-typed date reads as empty; saving it would clear the field.
    for (const input of e.currentTarget.querySelectorAll<HTMLInputElement>("input[type=date]")) {
      if (input.validity.badInput) found[input.name] = "must be a complete date";
    }
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    onPendingChange(true);
    try {
      if (item) {
        const body = updateItemBody(item, values, customFields);
        if (body) await update.mutateAsync({ item, body });
      } else {
        await create.mutateAsync(createItemBody(values, customFields));
      }
      onDone();
    } catch (error) {
      handleFailure(error);
    } finally {
      onPendingChange(false);
    }
  }

  const stale = failure instanceof ApiError && (failure.isStale || failure.status === 404);
  // Errors on fields the form does not show (none expected) still need a place.
  const shown = new Set(["title", "description", "estimate", "parentId", "columnId", "sprintId", "level"]);
  for (const f of customFields) shown.add(fieldErrorKey(f.id));
  const other = Object.entries(errors).filter(([field]) => !shown.has(field));

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              // The new version arrives through the list; the form remounts with it.
              <Button size="sm" onClick={() => reload()}>
                Reload
              </Button>
            )
          }
        />
      )}
      {other.length > 0 && (
        <ul className="text-small text-danger">
          {other.map(([field, message]) => (
            <li key={field}>{`${field.startsWith("fields.") ? "A custom field" : field} ${message}`}</li>
          ))}
        </ul>
      )}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        {item ? (
          <div className="flex flex-col gap-1">
            <span className="text-label text-ink">Level</span>
            <span className="flex h-10 items-center text-body text-ink-muted">{project.levels[item.level]}</span>
          </div>
        ) : (
          <Field label="Level" error={said("Level", errors.level)}>
            {(p) => (
              <Select {...p} value={values.level} onChange={(e) => onLevelChange(Number(e.target.value))}>
                {project.levels.map((label, level) => (
                  <option key={level} value={level}>
                    {label}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        )}

        <Field
          label="Parent"
          hint={
            values.level === 0
              ? "The top level has no parent."
              : parents.length === 0
                ? `No ${project.levels.slice(0, values.level).join(" or ")} items yet.`
                : undefined
          }
          error={said("Parent", errors.parentId)}
        >
          {(p) => (
            <Select {...p} value={values.parentId} onChange={(e) => set("parentId", e.target.value)}>
              <option value="">No parent</option>
              {parents.map((candidate) => (
                <option key={candidate.id} value={candidate.id}>
                  {`${candidate.key} · ${project.levels[candidate.level]} · ${candidate.title}`}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      <Field label="Title" error={said("Title", errors.title)}>
        {(p) => (
          <Input
            {...p}
            autoFocus
            value={values.title}
            maxLength={MAX_TITLE}
            placeholder="Book the dentist"
            onChange={(e) => set("title", e.target.value)}
          />
        )}
      </Field>

      <Field label="Description" hint="Optional." error={said("Description", errors.description)}>
        {(p) => (
          <Textarea
            {...p}
            value={values.description}
            maxLength={MAX_DESCRIPTION}
            onChange={(e) => set("description", e.target.value)}
          />
        )}
      </Field>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label="Estimate" hint="Points. Optional." error={said("Estimate", errors.estimate)}>
          {(p) => (
            <Input
              {...p}
              inputMode="decimal"
              value={values.estimate}
              placeholder="3"
              onChange={(e) => set("estimate", e.target.value)}
            />
          )}
        </Field>

        <Field label="Status" error={said("Status", errors.columnId)}>
          {(p) => (
            <Select {...p} value={values.columnId} onChange={(e) => set("columnId", e.target.value)}>
              {!item && <option value="">First to-do column</option>}
              {project.columns.map((column) => (
                <option key={column.id} value={column.id}>
                  {`${column.name} (${categoryLabel[column.category]})`}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      <Field
        label="Sprint"
        hint={sprints.length === 0 ? "No sprints yet. Plan one on the Sprints tab." : undefined}
        error={said("Sprint", errors.sprintId)}
      >
        {(p) => (
          <Select {...p} value={values.sprintId} onChange={(e) => set("sprintId", e.target.value)}>
            <option value="">Backlog (no sprint)</option>
            {sprintChoices.map((s) => (
              <option key={s.id} value={s.id}>
                {`${s.name} · ${formatRange(s.startDate, s.endDate)}${today ? ` · ${statusLabel[sprintStatus(s, today)]}` : ""}`}
              </option>
            ))}
          </Select>
        )}
      </Field>

      {customFields.length > 0 && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          {customFields.map((f) => (
            <CustomFieldInput
              key={f.id}
              field={f}
              value={values.fields[f.id] ?? ""}
              error={said(f.name, errors[fieldErrorKey(f.id)])}
              onChange={(value) => setValues((v) => ({ ...v, fields: { ...v.fields, [f.id]: value } }))}
            />
          ))}
        </div>
      )}
    </form>
  );
}
