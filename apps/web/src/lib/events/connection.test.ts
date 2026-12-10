import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EventsConnection, parseEvent, retryDelay, type LiveStatus, type SocketLike } from "./connection";

class FakeSocket implements SocketLike {
  onopen: SocketLike["onopen"] = null;
  onmessage: SocketLike["onmessage"] = null;
  onclose: SocketLike["onclose"] = null;
  onerror: SocketLike["onerror"] = null;
  closed = false;

  constructor(readonly url: string) {}

  close() {
    this.closed = true;
  }
  open() {
    this.onopen?.(new Event("open"));
  }
  receive(data: unknown) {
    this.onmessage?.({ data } as MessageEvent);
  }
  drop() {
    this.onclose?.({} as CloseEvent);
  }
}

function setup() {
  const sockets: FakeSocket[] = [];
  const statuses: LiveStatus[] = [];
  const onOpen = vi.fn();
  const onEvent = vi.fn();
  const connection = new EventsConnection({
    url: "ws://api.test/events",
    onOpen,
    onEvent,
    onStatus: (s) => statuses.push(s),
    createSocket: (url) => {
      const s = new FakeSocket(url);
      sockets.push(s);
      return s;
    },
    random: () => 0, // the shortest delay each time
  });
  const last = () => sockets[sockets.length - 1];
  return { connection, sockets, statuses, onOpen, onEvent, last };
}

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("EventsConnection", () => {
  it("connects, reports status, and passes events on", () => {
    const { connection, sockets, statuses, onOpen, onEvent, last } = setup();
    connection.start();
    expect(sockets).toHaveLength(1);
    expect(last().url).toBe("ws://api.test/events");
    expect(statuses).toEqual(["connecting"]);

    last().open();
    expect(statuses).toEqual(["connecting", "live"]);
    expect(onOpen).toHaveBeenCalledTimes(1);

    last().receive(JSON.stringify({ type: "resync" }));
    last().receive("not json");
    expect(onEvent).toHaveBeenCalledTimes(1);
    expect(onEvent).toHaveBeenCalledWith({ type: "resync" });
  });

  it("reconnects with growing delays, and resets them once connected", () => {
    const { connection, sockets, statuses, onOpen, last } = setup();
    connection.start();
    last().drop(); // never opened
    expect(statuses.at(-1)).toBe("offline");

    vi.advanceTimersByTime(499);
    expect(sockets).toHaveLength(1);
    vi.advanceTimersByTime(1); // attempt 0: 500 ms
    expect(sockets).toHaveLength(2);

    last().drop();
    vi.advanceTimersByTime(999);
    expect(sockets).toHaveLength(2);
    vi.advanceTimersByTime(1); // attempt 1: 1000 ms
    expect(sockets).toHaveLength(3);

    // Once open, the next drop starts from the shortest delay again, and
    // the reopen counts as an open (changes may have been missed).
    last().open();
    last().drop();
    vi.advanceTimersByTime(500);
    expect(sockets).toHaveLength(4);
    last().open();
    expect(onOpen).toHaveBeenCalledTimes(2);
  });

  it("stops for good: closes the socket and cancels a pending retry", () => {
    const { connection, sockets, last } = setup();
    connection.start();
    last().open();
    connection.stop();
    expect(last().closed).toBe(true);
    vi.advanceTimersByTime(60_000);
    expect(sockets).toHaveLength(1);

    connection.start();
    last().drop();
    connection.stop();
    vi.advanceTimersByTime(60_000);
    expect(sockets).toHaveLength(2);
  });

  it("retries at once when asked, e.g. back online", () => {
    const { connection, sockets, last } = setup();
    connection.start();
    connection.retryNow(); // connecting: nothing to do
    expect(sockets).toHaveLength(1);

    last().drop();
    connection.retryNow();
    expect(sockets).toHaveLength(2);
    vi.advanceTimersByTime(60_000); // the scheduled retry was cancelled
    expect(sockets).toHaveLength(2);
  });
});

describe("retryDelay", () => {
  it("doubles from 1 s up to 30 s, half of it random", () => {
    expect([0, 1, 2, 3, 4, 5, 6].map((a) => retryDelay(a, () => 1))).toEqual([
      1_000, 2_000, 4_000, 8_000, 16_000, 30_000, 30_000,
    ]);
    expect(retryDelay(0, () => 0)).toBe(500);
    expect(retryDelay(10, () => 0)).toBe(15_000);
  });
});

describe("parseEvent", () => {
  const change = {
    type: "change",
    projectId: "p",
    actionId: "a",
    action: "item.updated",
    entity: { kind: "item", id: "i", version: 2 },
  };

  it("accepts the two event types", () => {
    expect(parseEvent(JSON.stringify(change))).toEqual(change);
    expect(parseEvent(JSON.stringify({ type: "resync", extra: 1 }))).toEqual({ type: "resync" });
  });

  it("ignores anything else", () => {
    for (const data of [
      "",
      "null",
      "[]",
      JSON.stringify({ type: "hello" }),
      JSON.stringify({ ...change, entity: { kind: "item", id: "i" } }),
      new ArrayBuffer(2),
    ]) {
      expect(parseEvent(data)).toBeNull();
    }
  });
});
