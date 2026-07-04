package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	stylePlatform = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	styleSuccess  = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleSkip     = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	styleError    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleWarning  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	styleBold     = lipgloss.NewStyle().Bold(true)
)

var Verbose bool

func Platform(name string) string {
	return stylePlatform.Render(name)
}

func Success(msg string) {
	fmt.Println(styleSuccess.Render("✓ " + msg))
}

// Skip reports a book left untouched (already on disk, no preferred format,
// etc). It is gated behind --verbose: SyncSummary already rolls the count
// into one line, so an unattended weekly sync of a mature library doesn't
// print one line per already-downloaded book on every run.
func Skip(msg string) {
	if !Verbose {
		return
	}
	fmt.Println(styleSkip.Render("– " + msg))
}

func Failure(msg string) {
	fmt.Println(styleError.Render("✗ " + msg))
}

func Warning(msg string) {
	fmt.Println(styleWarning.Render("⚠ " + msg))
}

func Header(msg string) {
	fmt.Println(styleBold.Render(msg))
}

func Step(msg string) {
	if !Verbose {
		return
	}
	fmt.Println(styleDim.Render("  → " + msg))
}

func Dim(msg string) string {
	return styleDim.Render(msg)
}

// Accent renders text in the success colour without the leading glyph, for
// inline highlights like a search-result score.
func Accent(msg string) string {
	return styleSuccess.Render(msg)
}

func SyncSummary(platform string, downloaded, updated, skipped, updateAvailable, failed int) {
	fmt.Println()
	fmt.Printf("%s  downloaded %s  skipped %s\n",
		Platform(platform),
		styleSuccess.Render(fmt.Sprintf("%d", downloaded)),
		styleSkip.Render(fmt.Sprintf("%d", skipped)),
	)
	if updated > 0 {
		fmt.Println(styleSuccess.Render(fmt.Sprintf("  %d updated", updated)))
	}
	if updateAvailable > 0 {
		fmt.Println(styleWarning.Render(fmt.Sprintf("  %d update available", updateAvailable)))
	}
	if failed > 0 {
		fmt.Println(styleError.Render(fmt.Sprintf("  %d failed", failed)))
	}
}

func FailureSummary(failures []string) {
	if len(failures) == 0 {
		return
	}
	fmt.Println()
	fmt.Println(styleError.Render("Failed downloads:"))
	fmt.Println(strings.Repeat("─", 40))
	for _, f := range failures {
		fmt.Println(styleError.Render("  • " + f))
	}
}
