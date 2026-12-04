// The Solosprint API: generated types (from api-spec/openapi.yaml, regenerate
// with `pnpm gen:api`), the typed client and its errors.
import type { components, paths } from "./schema";

export type { components, paths };
export type Schemas = components["schemas"];

export { api, apiBaseUrl, ifMatch, unwrap } from "./client";
export { ApiError, errorMessage, type Problem } from "./errors";
