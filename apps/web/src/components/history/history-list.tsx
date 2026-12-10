"use client";

import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { describeGroup, groupEntries, knownNames, relativeTime, useHistory, type HistoryContext } from "@/lib/history";

/**
 * A project's history, or one entity's, newest first: one row per action,
 * with older pages on demand. Live updates keep it current.
 */
export function HistoryList({
  context,
  entityId,
  emptyTitle,
  emptyDescription,
}: {
  context: HistoryContext;
  /** Only this entity's history; its name is then left out of each row. */
  entityId?: string;
  emptyTitle: string;
  emptyDescription?: string;
}) {
  const history = useHistory(context.project.id, entityId);

  if (history.isPending) {
    return (
      <div className="flex justify-center py-8 text-ink-muted">
        <Spinner label="Loading history" className="size-5" />
      </div>
    );
  }
  if (history.isError) {
    return (
      <ErrorNotice
        error={history.error}
        action={
          <Button size="sm" onClick={() => history.refetch()} pending={history.isFetching}>
            Try again
          </Button>
        }
      />
    );
  }
  if (history.data.length === 0) {
    return <EmptyState title={emptyTitle} description={emptyDescription} />;
  }

  const now = new Date();
  const groups = groupEntries(history.data);
  const ctx = { ...context, known: knownNames(history.data) };

  return (
    <div className="flex flex-col gap-4">
      <ol className="flex flex-col">
        {groups.map((group) => {
          const { subject, lines } = describeGroup(group, ctx, entityId);
          const at = group.entries[0].at;
          return (
            <li
              key={group.actionId}
              className="grid grid-cols-[7rem_1fr] gap-4 border-b border-line py-3 last:border-b-0"
            >
              <time
                dateTime={at}
                title={new Date(at).toLocaleString()}
                className="pt-0.5 text-small text-ink-muted"
              >
                {relativeTime(at, now)}
              </time>
              <div className="flex min-w-0 flex-col gap-1">
                {subject && <p className="font-medium text-body text-ink wrap-break-word">{subject}</p>}
                <ul className="flex flex-col gap-0.5">
                  {lines.map((line, i) => (
                    <li key={i} className={subject ? "text-small text-ink-muted" : "text-body text-ink"}>
                      {line}
                    </li>
                  ))}
                </ul>
              </div>
            </li>
          );
        })}
      </ol>
      {history.hasNextPage && (
        <Button
          size="sm"
          className="self-center"
          onClick={() => history.fetchNextPage()}
          pending={history.isFetchingNextPage}
        >
          Show older
        </Button>
      )}
    </div>
  );
}
