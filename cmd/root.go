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
	rootCmd.AddCommand(indexCmd)
	rootCmd.AddCommand(searchCmd)
	rootCmd.AddCommand(askCmd)
}
