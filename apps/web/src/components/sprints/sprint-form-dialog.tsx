"use client";

import { useId, useState, type FormEvent } from "react";
import { Button, Dialog, ErrorNotice, Field, Input, Textarea } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  MAX_SPRINT_GOAL,
  MAX_SPRINT_NAME,
  createSprintBody,
  lengthInDays,
  sprintFormFrom,
  suggestSprint,
  updateSprintBody,
  useCreateSprint,
  useReloadSprints,
  useUpdateSprint,
  validateSprintForm,
  type SprintFormErrors,
  type SprintFormValues,
} from "@/lib/sprints";

type Sprint = Schemas["Sprint"];

/** What the dialog is for: a new sprint, or editing one. */
export type SprintDialogTarget = { mode: "create" } | { mode: "edit"; sprint: Sprint };

function said(subject: string, error?: string): string | undefined {
  return error && `${subject} ${error}`;
}

export function SprintFormDialog({
  projectId,
  sprints,
  today,
  target,
  onClose,
}: {
  projectId: string;
  /** Every sprint of the project, to suggest dates and catch overlaps. */
  sprints: readonly Sprint[];
  today: string;
  /** Null keeps the dialog closed. */
  target: SprintDialogTarget | null;
  onClose: () => void;
}) {
  const formId = useId();
  const [pending, setPending] = useState(false);
  const editing = target?.mode === "edit" ? target.sprint : undefined;

  return (
    <Dialog
      open={target !== null}
      onClose={onClose}
      title={editing ? `Edit ${editing.name}` : "New sprint"}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form={formId} pending={pending}>
            {editing ? "Save" : "Create sprint"}
          </Button>
        </>
      }
    >
      {/* Remount on each opening, and when the sprint changes underneath, so the form starts from fresh data. */}
      {target && (
        <SprintForm
          key={editing ? `${editing.id}:${editing.version}` : "new"}
          id={formId}
          projectId={projectId}
          sprints={sprints}
          today={today}
          sprint={editing}
          onDone={onClose}
          onPendingChange={setPending}
        />
      )}
    </Dialog>
  );
}

function SprintForm({
  id,
  projectId,
  sprints,
  today,
  sprint,
  onDone,
  onPendingChange,
}: {
  id: string;
  projectId: string;
  sprints: readonly Sprint[];
  today: string;
  sprint?: Sprint;
  onDone: () => void;
  onPendingChange: (pending: boolean) => void;
}) {
  const create = useCreateSprint(projectId);
  const update = useUpdateSprint(projectId);
  const reload = useReloadSprints(projectId);

  const [values, setValues] = useState<SprintFormValues>(() =>
    sprint ? sprintFormFrom(sprint) : { ...suggestSprint(sprints, today), goal: "" },
  );
  const [errors, setErrors] = useState<SprintFormErrors>({});
  const [failure, setFailure] = useState<unknown>(null);
  // The API's own overlap message, for a sprint this tab had not seen.
  const [conflict, setConflict] = useState<string | null>(null);

  function set<K extends keyof SprintFormValues>(field: K, value: SprintFormValues[K]) {
    setValues((v) => ({ ...v, [field]: value }));
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFailure(null);
    setConflict(null);
    const found = validateSprintForm(values, sprints, sprint?.id);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    onPendingChange(true);
    try {
      if (sprint) {
        const body = updateSprintBody(sprint, values);
        if (body) await update.mutateAsync({ sprint, body });
      } else {
        await create.mutateAsync(createSprintBody(values));
      }
      onDone();
    } catch (error) {
      if (error instanceof ApiError && error.status === 422 && Object.keys(error.fieldErrors).length > 0) {
        setErrors(error.fieldErrors);
      } else if (error instanceof ApiError && error.status === 409) {
        // A sprint created elsewhere took these days: say so on the dates,
        // and bring it into the list so the next check sees it.
        const detail = error.problem?.detail ?? "the dates overlap another sprint";
        setConflict(detail.charAt(0).toUpperCase() + detail.slice(1));
        void reload();
      } else {
        setFailure(error);
      }
    } finally {
      onPendingChange(false);
    }
  }

  const stale = failure instanceof ApiError && (failure.status === 412 || failure.status === 404);
  const days =
    values.startDate && values.endDate && !errors.startDate && !errors.endDate
      ? lengthInDays(values.startDate, values.endDate)
      : 0;
  const endError = said("End", errors.endDate) ?? conflict ?? undefined;

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              <Button size="sm" onClick={() => reload()}>
                Reload
              </Button>
            )
          }
        />
      )}

      <Field label="Name" error={said("Name", errors.name)}>
        {(p) => (
          <Input
            {...p}
            autoFocus
            value={values.name}
            maxLength={MAX_SPRINT_NAME}
            onChange={(e) => set("name", e.target.value)}
          />
        )}
      </Field>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label="Start" error={said("Start", errors.startDate)}>
          {(p) => (
            <Input {...p} type="date" value={values.startDate} onChange={(e) => set("startDate", e.target.value)} />
          )}
        </Field>
        <Field
          label="End"
          hint={days > 0 ? `Last day included · ${days} ${days === 1 ? "day" : "days"}` : "Last day included."}
          error={endError}
        >
          {(p) => (
            <Input
              {...p}
              type="date"
              value={values.endDate}
              min={values.startDate || undefined}
              onChange={(e) => set("endDate", e.target.value)}
            />
          )}
        </Field>
      </div>

      <Field label="Goal" hint="Optional. What this sprint is for." error={said("Goal", errors.goal)}>
        {(p) => (
          <Textarea
            {...p}
            value={values.goal}
            maxLength={MAX_SPRINT_GOAL}
            placeholder="Ship the board"
            onChange={(e) => set("goal", e.target.value)}
          />
        )}
      </Field>
    </form>
  );
}
