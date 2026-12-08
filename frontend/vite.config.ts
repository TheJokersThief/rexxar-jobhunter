import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  server: {
    // Connect routes are "/<proto package>.<Service>/<Method>". Proxying them
    // keeps the browser on one origin, so the backend needs no CORS setup.
    proxy: { "^/rexxar\\.": "http://127.0.0.1:8080" },
  },
});
