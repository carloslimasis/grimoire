package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/rag"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var indexCmd = &cobra.Command{
	Use:   "index [platform]",
	Short: "Build the local search index from your downloaded books",
	Long: "Extracts text from the ebooks in your library, splits it into chunks, and " +
		"embeds them into a local vector index used by `grimoire search` and `grimoire ask`. " +
		"Runs entirely offline against a local Ollama server. Re-running only re-indexes books " +
		"that are new or changed since the last run.",
	Args: cobra.MaximumNArgs(1),
	RunE: runIndex,
}

func init() {
	indexCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show each book as it is indexed or skipped")
}

func runIndex(cmd *cobra.Command, args []string) error {
	ui.Verbose = verbose

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	engine, err := newRAGEngine(cfg)
	if err != nil {
		return err
	}
	indexer, err := engine.Indexer()
	if err != nil {
		return err
	}

	var platformFilter string
	if len(args) == 1 {
		platformFilter = args[0]
	}

	ui.Header("Indexing library...")
	// Indexing embeds every chunk through Ollama, which can take a while on a
	// large library; give it a generous ceiling rather than the sync timeout.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()

	prog := rag.Progress{
		OnIndex: func(book string, chunks int) {
			ui.Success(fmt.Sprintf("%s %s", book, ui.Dim(fmt.Sprintf("(%d chunks)", chunks))))
		},
		OnSkip: func(book string) { ui.Skip(book) },
		OnFail: func(book string, err error) { ui.Failure(fmt.Sprintf("%s: %v", book, err)) },
	}

	stats, err := indexer.Run(ctx, platformFilter, prog)
	if err != nil {
		return err
	}

	fmt.Println()
	ui.Header(fmt.Sprintf("indexed %d  skipped %d  pruned %d  failed %d  (%d chunks added)",
		stats.Indexed, stats.Skipped, stats.Pruned, stats.Failed, stats.Chunks))
	return nil
}

// newRAGEngine builds a rag.Engine from config, shared by the index, search,
// and ask commands.
func newRAGEngine(cfg *config.Config) (*rag.Engine, error) {
	return rag.NewEngine(cfg.LibraryDir, rag.EngineConfig{
		OllamaURL:  cfg.RAG.OllamaURL,
		EmbedModel: cfg.RAG.EmbedModel,
		GenModel:   cfg.RAG.GenModel,
		IndexDir:   cfg.RAG.IndexDir,
		TopK:       cfg.RAG.TopK,
	})
}
