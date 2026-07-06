import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  // When embedded in the game server it is mounted at /spectator/; set
  // BASE_PATH=/spectator/ for that build. Defaults to root for standalone dev.
  base: process.env.BASE_PATH ?? "/",
  plugins: [react()],
  server: {
    port: 5174,
    proxy: {
      "/spectate": { target: "ws://localhost:8080", ws: true },
      "/stats": { target: "http://localhost:8080" },
    },
  },
});
