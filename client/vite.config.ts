import { defineConfig } from "vite";

// The game server runs on :8080 by default. In dev we proxy the WebSocket
// endpoints so the client can talk to it from the Vite dev origin.
export default defineConfig({
  server: {
    port: 5173,
    proxy: {
      "/ws": { target: "ws://localhost:8080", ws: true },
      "/spectate": { target: "ws://localhost:8080", ws: true },
      "/stats": { target: "http://localhost:8080" },
    },
  },
});
