import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { viteStaticCopy } from "vite-plugin-static-copy";

// The Go reader server (internal/reader) is the only backend this frontend
// ever talks to — see cmd/reader.go. In dev, `npm run dev` proxies API
// calls to it running separately (`go run . reader`, defaults to
// 127.0.0.1:8080) so the browser only ever talks to one origin. In
// production the built dist/ is embedded into the same Go binary and
// served from the same origin, so no proxy is needed there.
const BACKEND = "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    // pdf.js (via react-pdf, PdfReaderPage) needs its cmaps and standard
    // fonts available as static files at runtime for non-Latin/CJK text and
    // certain embedded fonts to render correctly — they aren't bundled into
    // the JS by the normal build, so they're copied into dist/ verbatim.
    viteStaticCopy({
      targets: [
        { src: "node_modules/pdfjs-dist/cmaps", dest: "" },
        { src: "node_modules/pdfjs-dist/standard_fonts", dest: "" },
      ],
    }),
  ],
  server: {
    proxy: {
      "/api": BACKEND,
      "/healthz": BACKEND,
    },
  },
  // Same proxy for `vite preview` (serves the production dist/ build
  // locally) — useful for a realistic pre-Docker smoke test of the built
  // bundle against a real backend, on one origin, without StrictMode's
  // dev-only double-invocation behavior in the way.
  preview: {
    proxy: {
      "/api": BACKEND,
      "/healthz": BACKEND,
    },
  },
});
