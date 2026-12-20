package cmd

import (
	"fmt"
	"strings"
)

// platformNames lists every Platform Name (CONTEXT.md) in sync order. It is
// the single list every command that targets one Platform validates against
// and offers for shell completion.
var platformNames = []string{"manning", "pragprog", "casa-do-codigo", "humble-bundle", "leanpub"}

// resolvePlatformName maps a command-line argument to its canonical Platform
// Name, ignoring case. Unknown names are an error listing the valid ones.
func resolvePlatformName(arg string) (string, error) {
	for _, name := range platformNames {
		if strings.EqualFold(arg, name) {
			return name, nil
		}
	}
	return "", fmt.Errorf("unknown platform %q — valid: %s", arg, strings.Join(platformNames, ", "))
}
