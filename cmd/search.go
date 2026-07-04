package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var searchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Semantic search over your indexed books (no LLM, fully offline)",
	Long: "Returns the passages in your library most relevant to the query, ranked by " +
		"semantic similarity. Pure retrieval — no answer is generated, so it needs only the " +
		"embedding model. Run `grimoire index` first.",
	Args: cobra.MinimumNArgs(1),
	RunE: runSearch,
}

func init() {
	searchCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show the matched passage text, not just the source")
}

func runSearch(cmd *cobra.Command, args []string) error {
	ui.Verbose = verbose

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	engine, err := newRAGEngine(cfg)
	if err != nil {
		return err
	}
	if engine.Count() == 0 {
		return fmt.Errorf("index is empty — run `grimoire index` first")
	}

	query := strings.Join(args, " ")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	hits, err := engine.Search(ctx, query)
	if err != nil {
		return err
	}
	if len(hits) == 0 {
		ui.Warning("no matches")
		return nil
	}

	for _, h := range hits {
		fmt.Printf("%s %s %s\n",
			ui.Accent(fmt.Sprintf("%.0f%%", h.Score*100)),
			h.Book,
			ui.Dim("— "+h.Chapter),
		)
		if verbose {
			fmt.Println(ui.Dim("    " + snippet(h.Text, 280)))
		}
	}
	return nil
}

// snippet trims text to at most n runes for a compact preview.
func snippet(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
