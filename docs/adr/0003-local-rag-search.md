# ADR 0003 — Local RAG search over the downloaded library

**Status:** Accepted

## Context

grimoire downloads ebooks and leaves them as files on disk. The ROADMAP had
rejected "search / list / grep over the local library" on the grounds that
`find` and `ls` already solve it — but that reasoning is about searching *file
names*. It does not cover the genuinely different capability of searching the
*contents* of the books: "which of my books explains exponential backoff, and
what does it say?" That question can't be answered by `find`, and answering it
well is a Retrieval-Augmented Generation (RAG) problem: extract text, embed it,
retrieve the most relevant passages, and optionally have an LLM answer from
them.

The maintainer wanted this feature to run **100% locally/offline** (no API keys,
nothing leaving the machine) and to live **inside the grimoire binary** as new
subcommands, reusing the existing config, UI, and library layout.

## Decision

Add three subcommands — `grimoire index`, `grimoire search`, `grimoire ask` —
backed by a new `internal/rag` package. The pipeline is:

1. **Extract** readable text from each book. EPUB is a ZIP of XHTML, so this
   needs only the standard library plus `golang.org/x/net/html` (already a
   dependency). One titled Section per spine document.
2. **Chunk** each Section into ~800-word overlapping Chunks carrying book /
   platform / chapter metadata for citations.
3. **Embed** each Chunk with a local **Ollama** embedding model
   (`nomic-embed-text` by default) over `POST /api/embed`.
4. **Store** the vectors in [chromem-go](https://github.com/philippgille/chromem-go),
   a pure-Go embedded vector database — no CGo, no external service, persists to
   a directory.
5. **Retrieve** the top-K nearest Chunks for a query (that is all `search`
   does), and for `ask` feed them to a local Ollama generation model
   (`llama3.2` by default) with an instruction to answer only from them and cite
   the sources.

Indexing is **incremental**: a `manifest.json` next to the vectors records a
size+mtime signature per book, so a re-run only re-embeds new or changed books
and prunes ones deleted from disk (the same idea as the Edition Sidecar of
ADR-0002).

The generation step is kept behind a small seam so a higher-quality backend
(e.g. the Claude API) could be added later without disturbing extraction,
chunking, indexing, or retrieval — but no such backend ships here.

## Alternatives considered

- **Cloud embeddings + hosted LLM** (e.g. Voyage embeddings + Claude, with
  inline citations) — higher answer quality and trivial setup, but requires an
  API key and network access, conflicting with the maintainer's offline/private
  requirement and with grimoire's "no network in tests" convention. Rejected in
  favour of a fully local stack; left as a future pluggable backend.

- **A separate companion binary** (`grimoire-rag`) reading the library directory
  as a contract — would keep grimoire itself strictly download-only. Rejected:
  the maintainer owns the roadmap and preferred one binary reusing existing
  config/UI; content search is a new capability, not a reopening of the
  file-name-search decision.

- **Local embeddings via ONNX / a bundled model** (onnxruntime-go, etc.) — avoids
  the Ollama runtime dependency but pulls in CGo and native libraries and makes
  cross-platform builds far harder. Ollama is a single well-known local runtime
  that serves both embeddings and generation over plain HTTP, so grimoire talks
  to it the same way it talks to any scraped endpoint (and tests fake it with
  `httptest`). Rejected ONNX on build-complexity grounds.

- **sqlite-vec / a SQLite-backed vector store** — capable, but the Go bindings
  need CGo. chromem-go is pure Go, embeds directly, and persists to a directory,
  matching grimoire's zero-CGo, zero-service posture.

- **Keyword / BM25 full-text search first** (e.g. `bleve`) — simpler and needs no
  models, and remains a reasonable future addition (hybrid BM25 + vector). But it
  does not deliver the semantic "ask a question, get an answer" experience that
  motivated the feature. Recorded as a possible Phase 0 / complement, not the
  primary approach.

## Consequences

- A new external **runtime dependency for this feature only**: Ollama. It is
  optional — `sync`, `list`, `doctor`, etc. work without it, and `grimoire
  doctor` reports Ollama reachability as `[WARN]` (never `[FAIL]`) once an index
  exists, so a `doctor && sync` chain is unaffected.
- Two new Go dependencies: `github.com/philippgille/chromem-go` (pure Go) and
  the already-present `golang.org/x/net/html`.
- The Index lives outside the Local Library (default `{config dir}/index`), so
  books stay a clean directory of files — consistent with the ROADMAP's
  "files just sit on disk" stance for the library itself.
- **EPUB only at first.** PDF extraction needs a heavier dependency and is
  noisier; it is deferred (roadmap Phase 3). PDFs are discovered but reported as
  unsupported and skipped, so adding PDF support later is a drop-in extractor.
- Everything is testable offline: the Ollama clients take an injected base URL /
  HTTP client, so `httptest` fakes both `/api/embed` and `/api/generate`, and the
  vector store is exercised with a deterministic in-test embedding function. No
  real network, model, or server in the test suite.
