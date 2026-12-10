import type { Schemas } from "@/lib/api";

type FeedEvent = Schemas["Event"];

/** Where the change feed is, straight on the API (not through /api). */
export const eventsUrl = process.env.NEXT_PUBLIC_API_WS_URL ?? "ws://localhost:8080/events";

export type LiveStatus = "connecting" | "live" | "offline";

/** Reconnect delays: doubling from the base, capped (ADR-0004). */
export const RETRY_BASE_MS = 1_000;
export const RETRY_MAX_MS = 30_000;

/**
 * The wait before reconnect attempt `attempt` (0 for the first): half of
 * the doubled delay is fixed and half random, so tabs that lost the
 * server together do not come back together.
 */
export function retryDelay(attempt: number, random: () => number = Math.random): number {
  const ceiling = Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** attempt);
  return Math.round(ceiling / 2 + (random() * ceiling) / 2);
}

/** The part of the browser's WebSocket this uses, so tests can fake it. */
export type SocketLike = {
  onopen: ((event: Event) => void) | null;
  onmessage: ((event: MessageEvent) => void) | null;
  onclose: ((event: CloseEvent) => void) | null;
  onerror: ((event: Event) => void) | null;
  close(): void;
};

export type ConnectionOptions = {
  url: string;
  /** Called on every open, first or not: anything may have changed since. */
  onOpen: () => void;
  onEvent: (event: FeedEvent) => void;
  onStatus: (status: LiveStatus) => void;
  createSocket?: (url: string) => SocketLike;
  random?: () => number;
};

/**
 * Keeps one socket to the change feed open: reconnects with backoff when
 * it drops, until stopped.
 */
export class EventsConnection {
  private socket: SocketLike | null = null;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private attempt = 0;
  private stopped = true;

  constructor(private readonly options: ConnectionOptions) {}

  start(): void {
    if (!this.stopped) return;
    this.stopped = false;
    this.connect();
  }

  stop(): void {
    this.stopped = true;
    this.clearRetry();
    const socket = this.socket;
    this.socket = null;
    if (socket) {
      socket.onopen = socket.onmessage = socket.onclose = socket.onerror = null;
      socket.close();
    }
  }

  /** Reconnects now if waiting to, e.g. when the browser is back online. */
  retryNow(): void {
    if (this.stopped || this.socket) return;
    this.clearRetry();
    this.attempt = 0;
    this.connect();
  }

  private connect(): void {
    const { url, onOpen, onEvent, onStatus } = this.options;
    const createSocket = this.options.createSocket ?? ((u: string) => new WebSocket(u));
    onStatus("connecting");

    const socket = createSocket(url);
    this.socket = socket;
    socket.onopen = () => {
      this.attempt = 0;
      onStatus("live");
      onOpen();
    };
    socket.onmessage = ({ data }: MessageEvent) => {
      const event = parseEvent(data);
      if (event) onEvent(event);
    };
    // A failed connection also closes, so retrying lives in onclose only.
    socket.onclose = () => {
      this.socket = null;
      if (this.stopped) return;
      onStatus("offline");
      const delay = retryDelay(this.attempt, this.options.random);
      this.attempt++;
      this.retryTimer = setTimeout(() => {
        this.retryTimer = null;
        this.connect();
      }, delay);
    };
  }

  private clearRetry(): void {
    if (this.retryTimer !== null) clearTimeout(this.retryTimer);
    this.retryTimer = null;
  }
}

/** The event in a message, or null for anything else. */
export function parseEvent(data: unknown): FeedEvent | null {
  if (typeof data !== "string") return null;
  try {
    const value: unknown = JSON.parse(data);
    if (typeof value !== "object" || value === null) return null;
    const type = (value as { type?: unknown }).type;
    if (type === "resync") return { type };
    if (type === "change") {
      const e = value as Partial<Schemas["ChangeEvent"]>;
      const entity = e.entity;
      if (typeof e.projectId === "string" && typeof e.action === "string" && entity &&
        typeof entity.id === "string" && typeof entity.kind === "string" && typeof entity.version === "number") {
        return value as Schemas["ChangeEvent"];
      }
    }
  } catch {
    // Not JSON.
  }
  return null;
}
