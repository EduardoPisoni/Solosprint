"use client";

import { useState } from "react";
import { Button, Dialog, ErrorNotice } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { useDeleteSprint, useReloadSprints } from "@/lib/sprints";

type Sprint = Schemas["Sprint"];

/** Confirms a delete, saying how many items go back to the backlog. */
export function DeleteSprintDialog({
  projectId,
  target,
  onClose,
}: {
  projectId: string;
  /** Null keeps the dialog closed. */
  target: { sprint: Sprint; items: number } | null;
  onClose: () => void;
}) {
  const remove = useDeleteSprint(projectId);
  const reload = useReloadSprints(projectId);
  const [failure, setFailure] = useState<unknown>(null);

  function close() {
    setFailure(null);
    remove.reset();
    onClose();
  }

  async function confirm() {
    if (!target) return;
    setFailure(null);
    try {
      await remove.mutateAsync(target.sprint);
      close();
    } catch (error) {
      setFailure(error);
    }
  }

  const items = target?.items ?? 0;
  const stale = failure instanceof ApiError && (failure.isStale || failure.status === 404);

  return (
    <Dialog
      open={target !== null}
      onClose={close}
      title={target ? `Delete ${target.sprint.name}?` : "Delete sprint?"}
      footer={
        <>
          <Button variant="ghost" onClick={close}>
            Cancel
          </Button>
          <Button variant="danger" onClick={confirm} pending={remove.isPending}>
            Delete sprint
          </Button>
        </>
      }
    >
      {failure !== null && (
        <ErrorNotice
          error={failure}
          action={
            stale && (
              <Button size="sm" onClick={() => reload().then(close)}>
                Reload
              </Button>
            )
          }
        />
      )}
      <p className="text-body text-ink-muted">
        {items === 0
          ? "The sprint has no items. This cannot be undone."
          : `Its ${items === 1 ? "item goes" : `${items} items go`} back to the backlog; no item is deleted.`}
      </p>
    </Dialog>
  );
}
