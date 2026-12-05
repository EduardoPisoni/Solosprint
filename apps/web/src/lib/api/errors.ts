import type { components } from "./schema";

export type Problem = components["schemas"]["Problem"];

function isProblem(value: unknown): value is Problem {
  return (
    typeof value === "object" &&
    value !== null &&
    typeof (value as Problem).title === "string" &&
    typeof (value as Problem).status === "number"
  );
}

/**
 * A failed API call. `problem` is the RFC 9457 body when the API sent one;
 * a proxy error or a network failure leaves it undefined.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly problem?: Problem;

  constructor(status: number, problem?: Problem) {
    super(problem?.detail ?? problem?.title ?? `Request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
  }

  static from(response: Response, body: unknown): ApiError {
    return new ApiError(response.status, isProblem(body) ? body : undefined);
  }

  /** Invalid fields and why, keyed by field path (422). Empty otherwise. */
  get fieldErrors(): Record<string, string> {
    return this.problem?.errors ?? {};
  }

  /**
   * The data on screen is out of date: 412 (someone changed the resource
   * since it was read) or 409 (a list it relied on changed). Reload, then
   * let the user retry.
   */
  get isStale(): boolean {
    return this.status === 409 || this.status === 412;
  }

  /** The request itself was wrong; sending it again will not help. */
  get isClientError(): boolean {
    return this.status >= 400 && this.status < 500;
  }
}

/** A message to show the user for any error a query or mutation throws. */
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 412) return "This changed somewhere else. Reload to see the latest version.";
    if (error.status === 409) return error.problem?.detail ?? "The list changed. Reload and try again.";
    if (error.status === 404) return "Not found. It may have been deleted.";
    if (error.status >= 500 || !error.problem) return "The server is not responding. Try again in a moment.";
    return error.message;
  }
  return "Could not reach the server. Check your connection and try again.";
}
