"use client";

import { useState } from "react";
import { Button, Dialog, ErrorNotice } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { useDeleteItem, useReloadItems } from "@/lib/items";

type WorkItem = Schemas["WorkItem"];

/**
 * Confirms a delete. An item with children goes with its whole subtree, and
 * the dialog says how many items that is before anything is removed.
 */
export function DeleteItemDialog({
  projectId,
  target,
  onClose,
}: {
  projectId: string;
  /** Null keeps the dialog closed. */
  target: { item: WorkItem; descendants: number } | null;
  onClose: () => void;
}) {
  const remove = useDeleteItem(projectId);
  const reload = useReloadItems(projectId);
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
      await remove.mutateAsync({ item: target.item, subtree: target.descendants > 0 });
      close();
    } catch (error) {
      setFailure(error);
    }
  }

  const descendants = target?.descendants ?? 0;
  const stale = failure instanceof ApiError && (failure.isStale || failure.status === 404);

  return (
    <Dialog
      open={target !== null}
      onClose={close}
      title={target ? `Delete ${target.item.key}?` : "Delete item?"}
      footer={
        <>
          <Button variant="ghost" onClick={close}>
            Cancel
          </Button>
          <Button variant="danger" onClick={confirm} pending={remove.isPending}>
            {descendants > 0 ? `Delete ${descendants + 1} items` : "Delete"}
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
      {target && (
        <div className="flex flex-col gap-2 text-body text-ink">
          <p className="wrap-break-word font-medium">{target.item.title}</p>
          <p className="text-ink-muted">
            {descendants > 0
              ? `This also deletes the ${descendants === 1 ? "item" : `${descendants} items`} below it. It cannot be undone.`
              : "It cannot be undone."}
          </p>
        </div>
      )}
    </Dialog>
  );
}
