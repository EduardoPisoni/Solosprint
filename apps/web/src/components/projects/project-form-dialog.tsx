"use client";

import { useId, useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Button, Dialog, ErrorNotice, Field, Input } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import {
  LEVEL_PRESETS,
  MAX_LEVEL_NAME,
  MAX_NAME,
  createProjectBody,
  emptyProjectForm,
  normalizeKey,
  projectFormFrom,
  projectKeys,
  suggestKey,
  updateProjectBody,
  useCreateProject,
  useUpdateProject,
  validateProjectForm,
  type FormErrors,
  type ProjectFormValues,
} from "@/lib/projects";

type Project = Schemas["Project"];

/** "is required" from the form or the API, as a sentence: "Name is required". */
function said(subject: string, error?: string): string | undefined {
  return error && `${subject} ${error}`;
}

/**
 * Creates a project, or edits one when `project` is given. The key is set
 * once at creation; name and level labels can change later.
 */
export function ProjectFormDialog({
  open,
  onClose,
  project,
}: {
  open: boolean;
  onClose: () => void;
  project?: Project;
}) {
  const formId = useId();
  const [pending, setPending] = useState(false);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={project ? `Edit ${project.key}` : "New project"}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form={formId} pending={pending}>
            {project ? "Save" : "Create project"}
          </Button>
        </>
      }
    >
      {/* Remount on each opening, and when the project changes underneath, so the form starts from fresh data. */}
      {open && (
        <ProjectForm
          key={project ? `${project.id}:${project.version}` : "new"}
          id={formId}
          project={project}
          onDone={onClose}
          onPendingChange={setPending}
        />
      )}
    </Dialog>
  );
}

function ProjectForm({
  id,
  project,
  onDone,
  onPendingChange,
}: {
  id: string;
  project?: Project;
  onDone: () => void;
  onPendingChange: (pending: boolean) => void;
}) {
  const mode = project ? "edit" : "create";
  const queryClient = useQueryClient();
  const create = useCreateProject();
  const update = useUpdateProject();

  const [values, setValues] = useState<ProjectFormValues>(() =>
    project ? projectFormFrom(project) : emptyProjectForm(),
  );
  const [keyTouched, setKeyTouched] = useState(false);
  const [errors, setErrors] = useState<FormErrors>({});
  const [failure, setFailure] = useState<unknown>(null);

  function set<K extends keyof ProjectFormValues>(field: K, value: ProjectFormValues[K]) {
    setValues((v) => ({ ...v, [field]: value }));
  }

  function setLevel(i: number, label: string) {
    setValues((v) => ({ ...v, levels: v.levels.map((l, j) => (j === i ? label : l)) }));
  }

  function onNameChange(name: string) {
    setValues((v) => ({ ...v, name, key: mode === "create" && !keyTouched ? suggestKey(name) : v.key }));
  }

  /** Field errors from the API go next to their fields; anything else above the form. */
  function handleFailure(error: unknown) {
    if (error instanceof ApiError && error.status === 422 && Object.keys(error.fieldErrors).length > 0) {
      setErrors(error.fieldErrors);
    } else if (error instanceof ApiError && error.status === 409 && mode === "create") {
      setErrors({ key: "is already used by another project" });
    } else {
      setFailure(error);
    }
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFailure(null);
    const found = validateProjectForm(values, mode);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    onPendingChange(true);
    try {
      if (project) {
        const body = updateProjectBody(project, values);
        if (body) await update.mutateAsync({ project, body });
      } else {
        await create.mutateAsync(createProjectBody(values));
      }
      onDone();
    } catch (error) {
      handleFailure(error);
    } finally {
      onPendingChange(false);
    }
  }

  const stale = failure instanceof ApiError && failure.isStale;
  const levelsError = errors.levels;

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              // The new version arrives through the list; the form remounts with it.
              <Button size="sm" onClick={() => queryClient.invalidateQueries({ queryKey: projectKeys.all })}>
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
            maxLength={MAX_NAME}
            placeholder="Personal goals 2027"
            onChange={(e) => onNameChange(e.target.value)}
          />
        )}
      </Field>

      <Field
        label="Key"
        hint={
          mode === "create"
            ? "2 to 10 letters. Prefixes item keys, like LIFE-42. It cannot change later."
            : "Set when the project was created."
        }
        error={said("Key", errors.key)}
      >
        {(p) => (
          <Input
            {...p}
            value={values.key}
            readOnly={mode === "edit"}
            maxLength={10}
            placeholder="LIFE"
            className="font-mono uppercase read-only:bg-surface read-only:text-ink-muted"
            onChange={(e) => {
              setKeyTouched(true);
              set("key", normalizeKey(e.target.value));
            }}
          />
        )}
      </Field>

      <fieldset className="flex flex-col gap-3">
        <legend className="mb-1 text-label text-ink">Level labels</legend>
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-small text-ink-muted">Start from:</span>
          {LEVEL_PRESETS.map((preset) => (
            <Button key={preset.label} size="sm" variant="ghost" onClick={() => set("levels", [...preset.levels])}>
              {preset.label}
            </Button>
          ))}
        </div>
        <p className="text-small text-ink-muted">
          What each level of the hierarchy is called in this project, top first.
        </p>
        <ol className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {values.levels.map((level, i) => (
            <li key={i}>
              <Field label={`Level ${i + 1}`} error={said("Label", errors[`levels[${i}]`])}>
                {(p) => (
                  <Input
                    {...p}
                    value={level}
                    maxLength={MAX_LEVEL_NAME}
                    onChange={(e) => setLevel(i, e.target.value)}
                  />
                )}
              </Field>
            </li>
          ))}
        </ol>
        {levelsError && <p className="text-small text-danger">Levels {levelsError}</p>}
      </fieldset>
    </form>
  );
}
