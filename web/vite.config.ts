import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The app is built into the Go server's embed folder, so `go build` ships it.
// In development, `npm run dev` proxies the API to a running `smithy -no-open`.
export default defineConfig({
  plugins: [react()],
  build: { outDir: "../internal/server/dist", emptyOutDir: true },
  server: { proxy: { "/api": "http://127.0.0.1:8420" } },
});
