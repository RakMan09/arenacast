import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5174,
    proxy: {
      "/spectate": { target: "ws://localhost:8080", ws: true },
      "/stats": { target: "http://localhost:8080" },
    },
  },
});
