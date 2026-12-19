//go:build !embedweb

package webdist

import "embed"

// FS is the zero-value (empty) embed.FS for the default build — nothing is
// embedded, and server.go serves an API-only "no UI embedded" response for
// "/" instead of static files. Build with "-tags embedweb" (via `make
// desktop` or `make reader-dev`) to get the real thing — see webdist.go.
var FS embed.FS

const Enabled = false
