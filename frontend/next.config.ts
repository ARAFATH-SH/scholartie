import type { NextConfig } from "next";

// Where the Go API server listens. Read on the server only: the browser calls
// /api/v1 on this origin and Next.js forwards it, so there are no cross-origin
// requests. `next build` fixes the value at build time.
const apiUrl = (process.env.API_URL ?? "http://localhost:8080").replace(/\/+$/, "");

// No cacheComponents or partial prerendering: every page renders per request so that the
// Content-Security-Policy's nonce reaches Next.js's scripts (src/proxy.ts, slice 29.3); a
// prerendered static shell could not carry it.
const nextConfig: NextConfig = {
  // The production image (frontend/Dockerfile) runs the self-contained server `next build`
  // writes to .next/standalone; `next dev` ignores it.
  output: "standalone",
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // The check-email page moved from /register/check-email (docs/decisions.md).
  async redirects() {
    return [{ source: "/register/check-email", destination: "/check-email", permanent: false }];
  },
  async rewrites() {
    return [{ source: "/api/v1/:path*", destination: `${apiUrl}/api/v1/:path*` }];
  },
};

export default nextConfig;
