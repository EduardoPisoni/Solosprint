// Typed client for the Solosprint API.
//
// In the browser every call goes to /api on this origin, which next.config.ts
// rewrites to the Go API: no CORS, and the API URL stays out of the bundle.
// On the server there is no origin to be relative to, so it calls the API
// directly.
import createClient from "openapi-fetch";
import type { paths } from "./schema";
import { ApiError } from "./errors";

export const apiBaseUrl =
  typeof window === "undefined" ? (process.env.API_URL ?? "http://localhost:8080") : "/api";

export const api = createClient<paths>({ baseUrl: apiBaseUrl });

type Result<T> = { data?: T; error?: unknown; response: Response };

/**
 * Returns the body of a successful call, or throws an {@link ApiError}.
 * Wrap every call with it so queries and mutations fail the same way:
 *
 *   const { items } = await unwrap(api.GET("/projects/{projectId}/items", { params }));
 */
export async function unwrap<T>(call: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await call;
  if (!response.ok) throw ApiError.from(response, error);
  return data as T;
}

/**
 * The If-Match value for a resource at `version`. The API's ETag is the
 * version, quoted, so the one in the body is enough: no need to keep headers.
 */
export function ifMatch(version: number): string {
  return `"${version}"`;
}
