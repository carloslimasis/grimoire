package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

// Version is populated at build time via -ldflags (see the Makefile). When
// grimoire is built without ldflags (e.g., `go run .`), it stays as "dev".
var Version = "dev"

var rootCmd = &cobra.Command{
	Use:     "grimoire",
	Short:   "Download your purchased ebooks from Manning, Pragprog, Casa do Código, and Humble Bundle",
	Version: Version,
	// Cobra parses flags and validates args before this hook runs, so real
	// usage mistakes (unknown flag, too many args) still print the usage
	// text. Anything failing after this point is a runtime failure (rejected
	// login, unreachable store) — don't bury it under the full flag listing.
	PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		cmd.SilenceUsage = true
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(syncCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(configCmd)
}
