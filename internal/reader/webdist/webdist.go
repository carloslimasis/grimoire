//go:build embedweb

// Package webdist embeds the built frontend (web/dist, produced by `npm run
// build`) into the grimoire binary. It only does so when built with
// "-tags embedweb" (see webdist_stub.go for the default, UI-less build) —
// see the Makefile's `reader` target and docs/adr/0003 for why: embedding
// gives `grimoire reader` a working UI natively with zero extra files to
// misplace, at the cost of requiring web/dist to exist (be built) before
// `go build -tags embedweb` runs.
package webdist

import "embed"

// FS holds web/dist verbatim, rooted at "dist" — callers should
// fs.Sub(FS, "dist") before serving it. web/dist/.gitkeep is committed so
// this directive has something to embed even on a fresh checkout that
// hasn't run `npm run build` yet; a real build overwrites it with the
// actual site.
//
//go:embed all:dist
var FS embed.FS

// Enabled is true when the frontend was actually embedded — see
// webdist_stub.go for the false case. Server code branches on this instead
// of on a build tag directly, so internal/reader/server.go itself never
// needs one.
const Enabled = true
