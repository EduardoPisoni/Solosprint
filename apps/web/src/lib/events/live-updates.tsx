"use client";

import { useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { EventsConnection, eventsUrl, type LiveStatus } from "./connection";
import { applyEvent } from "./stale";

const LiveStatusContext = createContext<LiveStatus>("connecting");

/**
 * Keeps the data on screen current while other tabs and devices change it:
 * one socket per tab to the API's change feed, turned into query
 * invalidations (ADR-0004).
 */
export function LiveUpdates({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<LiveStatus>("connecting");

  useEffect(() => {
    const connection = new EventsConnection({
      url: eventsUrl,
      // Changes may have been missed while disconnected.
      onOpen: () => void queryClient.invalidateQueries(),
      onEvent: (event) => void applyEvent(event, queryClient),
      onStatus: setStatus,
    });
    const retryNow = () => connection.retryNow();
    connection.start();
    window.addEventListener("online", retryNow);
    return () => {
      window.removeEventListener("online", retryNow);
      connection.stop();
    };
  }, [queryClient]);

  return <LiveStatusContext value={status}>{children}</LiveStatusContext>;
}

/** Whether this tab is receiving changes. */
export function useLiveStatus(): LiveStatus {
  return useContext(LiveStatusContext);
}
