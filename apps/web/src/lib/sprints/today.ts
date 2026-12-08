"use client";

import { useSyncExternalStore } from "react";
import { localDate } from "./dates";

/**
 * Today in the user's time zone, as YYYY-MM-DD, kept current past
 * midnight. Null on the server and while hydrating: the server's day may
 * not be the user's, so nothing date-dependent goes into the HTML.
 */
export function useToday(): string | null {
  return useSyncExternalStore(subscribe, () => localDate(new Date()), () => null);
}

function subscribe(onChange: () => void): () => void {
  // Check every minute, and when the tab comes back: a sleeping laptop
  // skips timers.
  const timer = setInterval(onChange, 60_000);
  document.addEventListener("visibilitychange", onChange);
  return () => {
    clearInterval(timer);
    document.removeEventListener("visibilitychange", onChange);
  };
}
