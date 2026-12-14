"use client";

import { useId, useState, type FormEvent } from "react";
import { Button, Dialog, Field, Input } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { parseEstimate } from "@/lib/items";

type WorkItem = Schemas["WorkItem"];

/** A move the estimateBeforeStart rule holds until the item has an estimate. */
export type HeldMove = { item: WorkItem; body: Schemas["UpdateItem"]; column: Schemas["Column"] };

/**
 * Asks for the estimate a move needs, then sends the move with it in the
 * same request, so the card lands where it was dropped.
 */
export function EstimateDialog({
  held,
  onClose,
  onMove,
}: {
  held: HeldMove | null;
  onClose: () => void;
  onMove: (move: HeldMove, estimate: number) => void;
}) {
  const formId = useId();
  return (
    <Dialog
      open={held !== null}
      onClose={onClose}
      title="Estimate needed"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" form={formId}>
            Estimate and move
          </Button>
        </>
      }
    >
      {held && <EstimateForm key={held.item.id} id={formId} held={held} onMove={(estimate) => onMove(held, estimate)} />}
    </Dialog>
  );
}

function EstimateForm({ id, held, onMove }: { id: string; held: HeldMove; onMove: (estimate: number) => void }) {
  const [raw, setRaw] = useState("");
  const [error, setError] = useState<string>();

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    const estimate = parseEstimate(raw);
    if (typeof estimate !== "number") {
      setError(estimate === null ? "Estimate is required to start this item" : "Estimate must be a number of 0 or more");
      return;
    }
    onMove(estimate);
  }

  return (
    <form id={id} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      <p className="text-body text-ink">
        This project asks for an estimate before an item moves to {held.column.name}.{" "}
        <span className="font-mono text-code text-ink-muted">{held.item.key}</span> {held.item.title} has none yet.
      </p>
      <Field label="Estimate" hint="Points." error={error}>
        {(p) => <Input {...p} autoFocus inputMode="decimal" value={raw} onChange={(e) => setRaw(e.target.value)} />}
      </Field>
    </form>
  );
}
