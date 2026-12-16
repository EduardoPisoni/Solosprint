"use client";

import { useState } from "react";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { useProjectItems } from "@/lib/items";
import {
  categoryLabel,
  describeRules,
  fieldLevelsLabel,
  fieldTypeLabel,
  percentDone,
  summarizeProject,
} from "@/lib/projects";
import { cx } from "@/lib/cx";
import { FieldsDialog } from "./fields-dialog";
import { useCurrentProject } from "./project-shell";
import { RulesDialog } from "./rules-dialog";

type Project = Schemas["Project"];

/** A project at a glance: progress, and items per level and per column. */
export function ProjectOverview() {
  const project = useCurrentProject();
  return project && <Overview project={project} />;
}

function Overview({ project }: { project: Project }) {
  const items = useProjectItems(project.id);

  if (items.isPending) {
    return (
      <div className="flex justify-center py-12 text-ink-muted">
        <Spinner label="Loading items" className="size-6" />
      </div>
    );
  }
  if (items.isError) {
    return (
      <ErrorNotice
        error={items.error}
        action={
          <Button size="sm" onClick={() => items.refetch()} pending={items.isFetching}>
            Try again
          </Button>
        }
      />
    );
  }

  const summary = summarizeProject(project, items.data);
  const percent = percentDone(summary);

  return (
    <div className="flex flex-col gap-8">
      <section aria-labelledby="progress" className="flex flex-col gap-3">
        <h2 id="progress" className="font-display text-heading text-ink">
          Progress
        </h2>
        {summary.total === 0 ? (
          <EmptyState
            title="Nothing planned yet"
            description={`Break the project into ${project.levels.map((l) => l.toLowerCase()).join(", ")} items. They will show up here.`}
          />
        ) : (
          <div className="flex flex-col gap-2 rounded-lg border border-line bg-surface-raised p-5">
            <p className="text-body text-ink">
              <span className="font-display text-title">{percent}%</span>{" "}
              <span className="text-ink-muted">
                done · {summary.done} of {summary.total} items
              </span>
            </p>
            <div
              role="progressbar"
              aria-label="Items done"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={percent}
              className="h-2 overflow-hidden rounded-pill bg-surface"
            >
              <div className="h-full rounded-pill bg-flow" style={{ width: `${percent}%` }} />
            </div>
          </div>
        )}
      </section>

      <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
        <section aria-labelledby="levels" className="flex flex-col gap-3">
          <h2 id="levels" className="font-display text-heading text-ink">
            Levels
          </h2>
          <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
            {summary.levels.map((l) => (
              <li key={l.level} className="flex items-center justify-between gap-4 px-5 py-3">
                <span className="flex items-center gap-3">
                  <span className="font-mono text-code text-ink-muted">L{l.level + 1}</span>
                  <span className="text-body text-ink">{l.label}</span>
                </span>
                <span className="font-mono text-code text-ink">{l.count}</span>
              </li>
            ))}
          </ol>
        </section>

        <section aria-labelledby="columns" className="flex flex-col gap-3">
          <h2 id="columns" className="font-display text-heading text-ink">
            Board columns
          </h2>
          <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
            {summary.columns.map((c) => (
              <li key={c.id} className="flex items-center justify-between gap-4 px-5 py-3">
                <span className="flex min-w-0 items-center gap-3">
                  <span className="truncate text-body text-ink">{c.name}</span>
                  {/* The category only adds something when the name does not already say it. */}
                  {c.name.toLowerCase() !== categoryLabel[c.category].toLowerCase() && (
                    <span className="text-small text-ink-muted">{categoryLabel[c.category]}</span>
                  )}
                </span>
                <span className={cx("font-mono text-code", c.overLimit ? "text-danger" : "text-ink")}>
                  {c.count}
                  {c.wipLimit !== undefined && <span className="text-ink-muted"> / {c.wipLimit}</span>}
                  {c.overLimit && <span className="ml-2 font-sans text-small">over limit</span>}
                </span>
              </li>
            ))}
          </ol>
        </section>
      </div>

      <WorkflowRules project={project} />
      <CustomFields project={project} />
    </div>
  );
}

/** The project's workflow rules, on or off, with a way to change them. */
function WorkflowRules({ project }: { project: Project }) {
  const [editing, setEditing] = useState(false);
  return (
    <section aria-labelledby="rules" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="rules" className="font-display text-heading text-ink">
          Workflow rules
        </h2>
        <Button size="sm" onClick={() => setEditing(true)}>
          Edit rules
        </Button>
      </div>
      <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
        {describeRules(project).map((rule) => (
          <li key={rule.name} className="flex items-start justify-between gap-4 px-5 py-3">
            <span className="flex min-w-0 flex-col">
              <span className="text-body text-ink">{rule.name}</span>
              <span className="text-small text-ink-muted">{rule.detail}</span>
            </span>
            <span
              className={cx(
                "shrink-0 rounded-pill border px-2 text-small",
                rule.on ? "border-brand bg-brand-soft text-ink" : "border-line text-ink-muted",
              )}
            >
              {rule.on ? "On" : "Off"}
            </span>
          </li>
        ))}
      </ul>
      <RulesDialog open={editing} onClose={() => setEditing(false)} project={project} />
    </section>
  );
}

/** The fields the project adds to its items, with a way to change them. */
function CustomFields({ project }: { project: Project }) {
  const [editing, setEditing] = useState(false);
  return (
    <section aria-labelledby="fields" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="fields" className="font-display text-heading text-ink">
          Custom fields
        </h2>
        <Button size="sm" onClick={() => setEditing(true)}>
          Edit fields
        </Button>
      </div>
      {project.fields.length === 0 ? (
        <EmptyState
          title="No custom fields"
          description="Add what your items need beyond the basics, such as a due date or a context."
        />
      ) : (
        <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
          {project.fields.map((field) => (
            <li key={field.id} className="flex items-start justify-between gap-4 px-5 py-3">
              <span className="flex min-w-0 flex-col">
                <span className="text-body text-ink wrap-break-word">{field.name}</span>
                <span className="text-small text-ink-muted wrap-break-word">
                  {fieldLevelsLabel(field, project.levels)}
                  {field.options && ` · ${field.options.map((o) => o.name).join(", ")}`}
                </span>
              </span>
              <span className="shrink-0 text-small text-ink-muted">{fieldTypeLabel[field.type]}</span>
            </li>
          ))}
        </ul>
      )}
      <FieldsDialog open={editing} onClose={() => setEditing(false)} project={project} />
    </section>
  );
}
