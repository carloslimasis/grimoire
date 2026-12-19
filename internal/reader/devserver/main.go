// Command devserver serves the Reader's UI and API over HTTP on the loopback
// interface, for development and for the e2e suite — the things that need a
// browser pointed at the Reader. It is not distributed: users read with the
// desktop app (ADR-0004), whose webview gets the same handler in-process.
//
//	make reader-dev     # builds it with the UI embedded and runs it
//
// It only ever listens on a loopback address: the API has no authentication,
// and serves every book in the library.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/reader"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "loopback address to listen on")
	flag.Parse()
	if err := run(*addr); err != nil {
		log.Fatalf("reader devserver: %v", err)
	}
}

func run(addr string) error {
	if err := requireLoopback(addr); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	// The e2e suite points this at its fixture library.
	libraryDir := cfg.LibraryDir
	if envDir := os.Getenv("GRIMOIRE_LIBRARY_DIR"); envDir != "" {
		libraryDir = envDir
	}
	srv, err := reader.NewServer(libraryDir, config.Dir())
	if err != nil {
		return fmt.Errorf("opening library: %w", err)
	}

	go srv.SyncNotebooks()

	fmt.Printf("Library %q, serving http://%s\n", libraryDir, addr)
	httpSrv := &http.Server{
		Addr:    addr,
		Handler: srv.Handler(),
		// Guards against slow-header connections. No overall read/write
		// timeout: whole book files stream through here.
		ReadHeaderTimeout: 10 * time.Second,
	}
	return httpSrv.ListenAndServe()
}

// requireLoopback rejects any address another machine could reach.
func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid --addr %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return errors.New("--addr must be a loopback address (127.0.0.1, ::1 or localhost): the reader API has no authentication")
}
