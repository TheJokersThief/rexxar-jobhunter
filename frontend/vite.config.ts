/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  test: {
    setupFiles: ["./src/testSetup.ts"],
    // Longer than the time that one query waits, so that the query reports.
    testTimeout: 20_000,
    // Vitest empties stylesheets. Tests read these ones.
    css: { include: [/index\.css/, /look\.css/, /library\.css/] },
  },
  server: {
    // Connect routes are "/<proto package>.<Service>/<Method>". Proxying them
    // keeps the browser on one origin, so the backend needs no CORS setup.
    proxy: { "^/rexxar\\.": "http://127.0.0.1:8080" },
  },
});
