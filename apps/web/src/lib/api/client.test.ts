import { describe, expect, it } from "vitest";
import { ifMatch, unwrap } from "./client";
import { ApiError, errorMessage } from "./errors";

function result<T>(status: number, data?: T, error?: unknown) {
  return Promise.resolve({ data, error, response: new Response(null, { status }) });
}

const invalid = {
  type: "about:blank",
  title: "Unprocessable Entity",
  status: 422,
  detail: "The request has invalid fields.",
  errors: { title: "is required" },
};

describe("unwrap", () => {
  it("returns the body of a successful call", async () => {
    await expect(unwrap(result(200, { status: "ok" }))).resolves.toEqual({ status: "ok" });
  });

  it("returns undefined for 204", async () => {
    await expect(unwrap(result(204))).resolves.toBeUndefined();
  });

  it("throws an ApiError carrying the problem", async () => {
    const err = await unwrap(result(422, undefined, invalid)).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(422);
    expect(err.message).toBe("The request has invalid fields.");
    expect(err.fieldErrors).toEqual({ title: "is required" });
    expect(err.isStale).toBe(false);
  });

  it("throws without a problem when the body is not one", async () => {
    const err = await unwrap(result(502, undefined, "<html>Bad Gateway</html>")).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.problem).toBeUndefined();
    expect(err.fieldErrors).toEqual({});
  });
});

describe("ApiError", () => {
  it.each([
    [409, true],
    [412, true],
    [404, false],
    [500, false],
  ])("isStale for %i is %s", (status, stale) => {
    expect(new ApiError(status).isStale).toBe(stale);
  });
});

describe("errorMessage", () => {
  it("explains a version conflict", () => {
    expect(errorMessage(new ApiError(412, { ...invalid, status: 412 }))).toMatch(/changed somewhere else/);
  });

  it("uses the problem detail for a client error", () => {
    expect(errorMessage(new ApiError(422, invalid))).toBe("The request has invalid fields.");
  });

  it("hides server internals", () => {
    expect(errorMessage(new ApiError(500))).toMatch(/server is not responding/);
  });

  it("covers network failures", () => {
    expect(errorMessage(new TypeError("Failed to fetch"))).toMatch(/Could not reach the server/);
  });
});

describe("ifMatch", () => {
  it("quotes the version like the API's ETag", () => {
    expect(ifMatch(3)).toBe('"3"');
  });
});
