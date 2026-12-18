import { createRequire } from "node:module";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, normalizePath, type Plugin } from "vite";
import { viteStaticCopy } from "vite-plugin-static-copy";

// The Go reader server (internal/reader) is the only backend this frontend
// ever talks to — see cmd/reader.go. In dev, `npm run dev` proxies API
// calls to it running separately (`go run . reader`, defaults to
// 127.0.0.1:8080) so the browser only ever talks to one origin. In
// production the built dist/ is embedded into the same Go binary and
// served from the same origin, so no proxy is needed there.
const BACKEND = "http://127.0.0.1:8080";

// react-pdf/pdf.js needs its cmaps and standard fonts available as plain
// static files at runtime (non-Latin/CJK text and certain embedded fonts
// render incorrectly without them) — they aren't bundled into the JS by
// the normal build. This is react-pdf's own documented Vite recipe
// (README "Support for cMaps"): resolve the real on-disk path via
// require.resolve rather than a hand-typed "node_modules/..." string —
// the latter makes vite-plugin-static-copy preserve that whole relative
// path under dist/ instead of flattening to dist/cmaps/, which was tried
// first here and silently produced dist/node_modules/pdfjs-dist/cmaps/,
// a path nothing ever requests.
const require = createRequire(import.meta.url);
const pdfjsDistPath = path.dirname(require.resolve("pdfjs-dist/package.json"));
const cMapsDir = normalizePath(path.join(pdfjsDistPath, "cmaps"));
const standardFontsDir = normalizePath(path.join(pdfjsDistPath, "standard_fonts"));

// foliate-js's view.js lazily imports its own PDF adapter (and, through it,
// the ~13 MB pdf.js copy vendored in foliate-js/vendor/pdfjs) from inside
// makeBook(). The Reader never takes that path — it hands view.open() a book
// it built itself, and PDFs go to react-pdf (ADR-0005) — but a bundler still
// follows every dynamic import() it can see. Swap that one module for an
// empty stub so the unused copy of pdf.js never ends up in dist/.
function stubFoliatePdf(): Plugin {
  const STUB_ID = "\0foliate-pdf-stub";
  return {
    name: "grimoire:stub-foliate-pdf",
    enforce: "pre",
    resolveId(source, importer) {
      if (source === "./pdf.js" && importer?.replaceAll("\\", "/").includes("/foliate-js/")) {
        return STUB_ID;
      }
      return null;
    },
    load(id) {
      if (id === STUB_ID) {
        return 'export const makePDF = () => { throw new Error("PDFs are rendered by react-pdf, not foliate-js"); };';
      }
      return null;
    },
  };
}

export default defineConfig({
  plugins: [
    stubFoliatePdf(),
    react(),
    tailwindcss(),
    viteStaticCopy({
      // vite-plugin-static-copy preserves the *whole* source path under
      // dest by default (its README: "Directory structure is always
      // preserved in the output... Use rename: { stripBase: true } for
      // flat copy") — without stripBase this produced
      // dist/home/.../node_modules/pdfjs-dist/cmaps/ instead of
      // dist/cmaps/, a path nothing ever requests.
      targets: [
        { src: cMapsDir, dest: "cmaps", rename: { stripBase: true } },
        { src: standardFontsDir, dest: "standard_fonts", rename: { stripBase: true } },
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
