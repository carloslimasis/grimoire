import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// The Go reader server (internal/reader) is the only backend this frontend
// ever talks to — see cmd/reader.go. In dev, `npm run dev` proxies API
// calls to it running separately (`go run . reader`, defaults to
// 127.0.0.1:8080) so the browser only ever talks to one origin. In
// production the built dist/ is embedded into the same Go binary and
// served from the same origin, so no proxy is needed there.
const BACKEND = "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/api": BACKEND,
      "/healthz": BACKEND,
    },
  },
});
