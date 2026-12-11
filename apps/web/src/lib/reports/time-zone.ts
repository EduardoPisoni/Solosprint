"use client";

import { useSyncExternalStore } from "react";

/**
 * The user's IANA time zone, such as "America/Sao_Paulo", which reports
 * end their days in. Null on the server and while hydrating: the server's
 * zone may not be the user's.
 */
export function useTimeZone(): string | null {
  return useSyncExternalStore(subscribe, browserTimeZone, () => null);
}

function browserTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
}

// The zone only changes when the user changes it in the system, which
// browsers report as nothing better than a focus change.
function subscribe(onChange: () => void): () => void {
  window.addEventListener("focus", onChange);
  return () => window.removeEventListener("focus", onChange);
}
