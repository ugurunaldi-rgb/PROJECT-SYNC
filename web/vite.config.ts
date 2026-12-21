import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// `npm run dev` proxies the API to a local `cloudsync serve`.
export default defineConfig({
  plugins: [react()],
  // The server's Content-Security-Policy refuses data: fonts, so never inline them.
  build: { assetsInlineLimit: 0, outDir: "dist", emptyOutDir: true },
  server: { proxy: { "/api": "http://localhost:8080", "/healthz": "http://localhost:8080" } },
});
