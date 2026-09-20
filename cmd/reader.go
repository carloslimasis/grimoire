package cmd

import (
	"fmt"
	"net/http"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/reader"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
)

var readerAddr string

var readerCmd = &cobra.Command{
	Use:   "reader",
	Short: "Serve a localhost web reader for your downloaded books",
	Long: `Start grimoire's web reader: a small HTTP API (and, when built with
"-tags embedweb", the bundled React UI) for browsing and reading the EPUB/PDF
books already synced to your local library.

Binds to 127.0.0.1 by default and has no authentication — it is meant for a
single user on their own machine. Do not change --addr to a non-loopback
address without adding your own auth/reverse-proxy layer in front of it.`,
	RunE: runReader,
}

func init() {
	readerCmd.Flags().StringVar(&readerAddr, "addr", "127.0.0.1:8080", "address to listen on (127.0.0.1 recommended — see command help)")
	rootCmd.AddCommand(readerCmd)
}

func runReader(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	srv, err := reader.NewServer(cfg.LibraryDir, config.Dir())
	if err != nil {
		return fmt.Errorf("starting reader: %w", err)
	}

	ui.Header("grimoire reader")
	fmt.Printf("  Library dir:  %s\n", cfg.LibraryDir)
	fmt.Printf("  Listening on: http://%s\n", readerAddr)
	fmt.Println()

	httpSrv := &http.Server{
		Addr:    readerAddr,
		Handler: srv.Handler(),
		// ReadHeaderTimeout guards against slow-header (slowloris-style)
		// connections. No overall ReadTimeout/WriteTimeout is set: this
		// endpoint streams whole book files, and a fixed write deadline
		// would cut off a legitimate large download to a slow client.
		ReadHeaderTimeout: 10 * time.Second,
	}
	return httpSrv.ListenAndServe()
}
