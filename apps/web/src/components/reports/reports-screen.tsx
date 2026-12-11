"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState, type ReactNode } from "react";
import { useCurrentProject } from "@/components/projects/project-shell";
import { SprintPicker } from "@/components/sprints/sprint-picker";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import {
  AVERAGE_SPRINTS,
  averageCompleted,
  burndownSeries,
  formatAmount,
  hasStarted,
  preferredUnit,
  reportSprint,
  useBurndown,
  useTimeZone,
  useVelocity,
  type Unit,
} from "@/lib/reports";
import { formatDay, formatRange, progressLabel, sprintStatus, statusLabel, useSprints, useToday } from "@/lib/sprints";
import { BurndownChart } from "./burndown-chart";
import { VelocityChart } from "./velocity-chart";

type Project = Schemas["Project"];
type Sprint = Schemas["Sprint"];

/** Burndown of a sprint and velocity across sprints (ADR-0005). */
export function ReportsScreen() {
  const project = useCurrentProject();
  return project && <Reports project={project} />;
}

function Reports({ project }: { project: Project }) {
  const sprints = useSprints(project.id);
  // Both null on the server and while hydrating: they are the user's.
  const today = useToday();
  const tz = useTimeZone();
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  // Null until the user picks a unit; until then the burndown's data picks it.
  const [chosenUnit, setUnit] = useState<Unit | null>(null);

  const sprint = sprints.data && today ? reportSprint(sprints.data, today, searchParams.get("sprint")) : undefined;
  const burndown = useBurndown(project.id, sprint?.id, tz);
  const velocity = useVelocity(project.id, tz);
  const unit = chosenUnit ?? (burndown.data ? preferredUnit(burndown.data) : "points");

  function choose(id: string) {
    router.replace(`${pathname}?sprint=${id}`, { scroll: false });
  }

  return (
    <section aria-labelledby="reports" className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="reports" className="font-display text-heading text-ink">
          Reports
        </h2>
        <UnitToggle value={unit} onChange={setUnit} />
      </div>

      {sprints.isError ? (
        <ErrorNotice error={sprints.error} action={<Retry query={sprints} />} />
      ) : !sprints.data || !today || !tz ? (
        <Loading label="Loading reports" />
      ) : sprints.data.length === 0 ? (
        <EmptyState
          title="No sprints yet"
          description="Reports follow your sprints: plan one and bring items into it, and the burndown fills in day by day."
          action={
            <Link
              href={`/projects/${project.id}/sprints`}
              className="inline-flex h-10 items-center rounded-md bg-brand px-4 text-body font-medium text-on-brand hover:brightness-95"
            >
              Go to sprints
            </Link>
          }
        />
      ) : (
        <>
          <Card
            title="Burndown"
            aside={sprint && <SprintPicker sprints={sprints.data} today={today} value={sprint.id} onChange={choose} />}
          >
            {sprint && <SprintLine sprint={sprint} today={today} />}
            {burndown.isError ? (
              <ErrorNotice error={burndown.error} action={<Retry query={burndown} />} />
            ) : !burndown.data || !sprint ? (
              <Loading label="Loading the burndown" />
            ) : (
              <div className={cx("flex flex-col gap-4 transition-opacity", burndown.isPlaceholderData && "opacity-60")}>
                <IgnoredEstimates items={burndown.data.ignoredEstimates} unit={unit} />
                {hasStarted(burndown.data) ? (
                  <BurndownChart points={burndownSeries(burndown.data, unit)} unit={unit} sprintName={sprint.name} />
                ) : (
                  <p className="text-body text-ink-muted">
                    {`${sprint.name} starts on ${formatDay(sprint.startDate)}. Its burndown fills in from the end of its first day.`}
                  </p>
                )}
              </div>
            )}
          </Card>

          <Card title="Velocity">
            {velocity.isError ? (
              <ErrorNotice error={velocity.error} action={<Retry query={velocity} />} />
            ) : !velocity.data ? (
              <Loading label="Loading velocity" />
            ) : velocity.data.length === 0 ? (
              <p className="text-body text-ink-muted">Velocity shows once a sprint has finished: what it committed to, and what it completed.</p>
            ) : (
              <>
                <Average sprints={velocity.data} unit={unit} />
                <VelocityChart sprints={velocity.data} unit={unit} />
              </>
            )}
          </Card>
        </>
      )}
    </section>
  );
}

function Card({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
  const id = `report-${title.toLowerCase()}`;
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4 rounded-lg border border-line bg-surface-raised p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 id={id} className="font-display text-heading text-ink">
          {title}
        </h3>
        {aside}
      </div>
      {children}
    </section>
  );
}

/** Points or items, for every chart on the page. */
function UnitToggle({ value, onChange }: { value: Unit; onChange: (unit: Unit) => void }) {
  const options: { unit: Unit; label: string }[] = [
    { unit: "points", label: "Points" },
    { unit: "items", label: "Items" },
  ];
  return (
    <div role="group" aria-label="Measure in" className="flex rounded-md border border-line-strong p-0.5">
      {options.map((o) => (
        <button
          key={o.unit}
          type="button"
          aria-pressed={value === o.unit}
          onClick={() => onChange(o.unit)}
          className={cx(
            "h-8 rounded-sm px-3 text-small font-medium transition-colors duration-[120ms]",
            value === o.unit ? "bg-brand-soft text-brand-ink" : "text-ink-muted hover:text-ink",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

function SprintLine({ sprint, today }: { sprint: Sprint; today: string }) {
  const status = sprintStatus(sprint, today);
  return (
    <p className="text-small text-ink-muted">
      {formatRange(sprint.startDate, sprint.endDate)}
      {status === "active" ? ` · ${progressLabel(sprint, today)}` : ` · ${statusLabel[status]}`}
      {sprint.goal && ` · ${sprint.goal}`}
    </p>
  );
}

/** Says which estimates the burndown leaves out, so no points vanish unexplained. */
function IgnoredEstimates({ items, unit }: { items: readonly Schemas["ItemRef"][]; unit: Unit }) {
  if (items.length === 0 || unit === "items") return null;
  const keys = items.map((i) => i.key).join(", ");
  return (
    <p className="rounded-md bg-surface px-3 py-2 text-small text-ink-muted">
      <span className="font-medium text-ink">Not counted: </span>
      {items.length === 1
        ? `the estimate of ${keys}, because some of its children are planned in this sprint. Their own estimates count instead.`
        : `the estimates of ${keys}, because some of their children are planned in this sprint. Their own estimates count instead.`}
    </p>
  );
}

function Average({ sprints, unit }: { sprints: readonly Schemas["SprintVelocity"][]; unit: Unit }) {
  const average = averageCompleted(sprints, unit);
  if (average === null) return null;
  const count = Math.min(sprints.length, AVERAGE_SPRINTS);
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-small text-ink-muted">
        {count === 1 ? "Completed in the last sprint" : `Average completed, last ${count} sprints`}
      </span>
      <span className="text-heading font-semibold text-ink">{formatAmount(average, unit)}</span>
    </div>
  );
}

function Retry({ query }: { query: { refetch: () => unknown; isFetching: boolean } }) {
  return (
    <Button size="sm" onClick={() => query.refetch()} pending={query.isFetching}>
      Try again
    </Button>
  );
}

function Loading({ label }: { label: string }) {
  return (
    <div className="flex justify-center py-12 text-ink-muted">
      <Spinner label={label} className="size-6" />
    </div>
  );
}
