import { defineConfig } from "vite";

// Served as a GitHub Pages "project site" at https://<user>.github.io/arenacast/,
// so the base path must match the repo name. Override with BASE_PATH for other
// hosts (e.g. BASE_PATH=/ for a user site or local root).
export default defineConfig({
  base: process.env.BASE_PATH ?? "/arenacast/",
  build: {
    // The .wasm asset can exceed Vite's default inline/report threshold.
    chunkSizeWarningLimit: 4096,
  },
});
