import type { NextConfig } from "next";

// Where the Go API listens. The browser never calls it directly: it calls
// /api/* on this origin and the rewrite below forwards it, so the API needs
// no CORS. Read at build time; set it before `pnpm build` in production.
const apiUrl = process.env.API_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiUrl}/:path*` }];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
