"use client";

import { useId, useState, type FormEvent, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Button, Dialog, ErrorNotice, Field, Input } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  MAX_WIP_LIMIT,
  projectKeys,
  rulesFormFrom,
  updateRulesBody,
  useUpdateProject,
  validateRulesForm,
  type RulesFormValues,
} from "@/lib/projects";

type Project = Schemas["Project"];

/** Edits the project's workflow rules and the WIP limits the first one enforces. */
export function RulesDialog({ open, onClose, project }: { open: boolean; onClose: () => void; project: Project }) {
  const formId = useId();
  const [pending, setPending] = useState(false);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Workflow rules"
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
        <RulesForm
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

function RulesForm({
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
  const [values, setValues] = useState<RulesFormValues>(() => rulesFormFrom(project));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState<unknown>(null);

  function set<K extends keyof RulesFormValues>(field: K, value: RulesFormValues[K]) {
    setValues((v) => ({ ...v, [field]: value }));
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFailure(null);
    const found = validateRulesForm(project, values);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const body = updateRulesBody(project, values);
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
  // Errors on fields the form does not show, such as a column the API refused.
  const other = Object.entries(errors).filter(([k]) => !/^columns\[\d+\]\.wipLimit$/.test(k));

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-5">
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
        Rules act on the next change. Turning one on moves nothing that is already on the board.
      </p>

      <fieldset className="flex flex-col gap-3">
        <legend className="mb-1 text-label text-ink">WIP limits</legend>
        <p className="text-small text-ink-muted">
          How many items a column can hold, counting the whole project, not only the sprint. Leave empty for no limit.
        </p>
        <ol className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {project.columns.map((c, i) => (
            <li key={c.id}>
              <Field
                label={c.name}
                error={errors[`columns[${i}].wipLimit`] && `Limit ${errors[`columns[${i}].wipLimit`]}`}
              >
                {(p) => (
                  <Input
                    {...p}
                    inputMode="numeric"
                    placeholder="No limit"
                    maxLength={String(MAX_WIP_LIMIT).length}
                    value={values.limits[c.id] ?? ""}
                    onChange={(e) => set("limits", { ...values.limits, [c.id]: e.target.value })}
                  />
                )}
              </Field>
            </li>
          ))}
        </ol>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-label text-ink">When a column is full</legend>
          <Choice
            type="radio"
            name="wipLimits"
            checked={values.wipLimits === "warn"}
            onChange={() => set("wipLimits", "warn")}
            label="Warn"
            description="The board shows the column over its limit. Cards still move in."
          />
          <Choice
            type="radio"
            name="wipLimits"
            checked={values.wipLimits === "block"}
            onChange={() => set("wipLimits", "block")}
            label="Block"
            description="The column refuses more cards until one leaves."
          />
        </fieldset>
      </fieldset>

      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 text-label text-ink">Automation</legend>
        <Choice
          type="checkbox"
          checked={values.parentFollowsChildren}
          onChange={(on) => set("parentFollowsChildren", on)}
          label="Parents follow their children"
          description="A parent moves to in progress when one of its children starts, to done when all of them are done, and back when one is reopened."
        />
        <Choice
          type="checkbox"
          checked={values.estimateBeforeStart}
          onChange={(on) => set("estimateBeforeStart", on)}
          label="Estimate before starting"
          description="An item needs an estimate before it moves to an in-progress or done column."
        />
      </fieldset>
    </form>
  );
}

function Choice({
  type,
  name,
  checked,
  onChange,
  label,
  description,
}: {
  type: "radio" | "checkbox";
  name?: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  description: ReactNode;
}) {
  const descriptionId = useId();
  return (
    <label className="flex cursor-pointer items-start gap-3 rounded-md border border-line px-3 py-2 has-checked:border-brand has-checked:bg-brand-soft/30">
      <input
        type={type}
        name={name}
        checked={checked}
        aria-describedby={descriptionId}
        onChange={(e) => onChange(e.target.checked)}
        className="mt-1 size-4 shrink-0 accent-brand"
      />
      <span className="flex flex-col">
        <span className="text-body text-ink">{label}</span>
        <span id={descriptionId} className="text-small text-ink-muted">
          {description}
        </span>
      </span>
    </label>
  );
}
