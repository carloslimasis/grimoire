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

var askCmd = &cobra.Command{
	Use:   "ask <question>",
	Short: "Ask a question and get an answer grounded in your books",
	Long: "Retrieves the passages most relevant to your question and asks a local LLM to " +
		"answer from them, citing the books it used. Runs entirely offline against a local " +
		"Ollama server. Run `grimoire index` first.",
	Args: cobra.MinimumNArgs(1),
	RunE: runAsk,
}

func init() {
	askCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show step-by-step progress")
}

func runAsk(cmd *cobra.Command, args []string) error {
	ui.Verbose = verbose

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	engine, err := newRAGEngine(cfg)
	if err != nil {
		return err
	}

	question := strings.Join(args, " ")
	// Generation with a local model can be slow; allow plenty of headroom.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	ui.Step("retrieving relevant passages...")
	answer, err := engine.Ask(ctx, question)
	if err != nil {
		return err
	}

	fmt.Println(answer.Text)

	if len(answer.Sources) > 0 {
		fmt.Println()
		ui.Header("Sources:")
		seen := map[string]bool{}
		for _, s := range answer.Sources {
			key := s.Book + " — " + s.Chapter
			if seen[key] {
				continue
			}
			seen[key] = true
			fmt.Printf("  %s %s\n", s.Book, ui.Dim("— "+s.Chapter))
		}
	}
	return nil
}
