package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list [platform]",
	Short: "List purchased ebooks from your library",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runList,
}

func init() {
	listCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show step-by-step progress (useful for debugging)")
}

func runList(cmd *cobra.Command, args []string) error {
	ui.Verbose = verbose

	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	ctx := context.Background()

	platforms, err := buildPlatforms(ctx, creds, args)
	if err != nil {
		return err
	}

	for _, p := range platforms {
		books, err := p.Books(ctx)
		if err != nil {
			ui.Failure(fmt.Sprintf("%s: %v", p.Name(), err))
			continue
		}

		ui.Header(fmt.Sprintf("%s (%d books)", ui.Platform(p.Name()), len(books)))
		for _, book := range books {
			formats := ui.Dim("[" + strings.Join(book.Formats, ", ") + "]")
			fmt.Printf("  %s %s\n", book.Title, formats)
		}
		fmt.Println()
	}
	return nil
}
