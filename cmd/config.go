package cmd

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage grimoire configuration",
}

var setCredentialsCmd = &cobra.Command{
	Use:   "set-credentials [platform]",
	Short: "Set login credentials for every platform, or just one",
	Long: `Interactive wizard for platform login credentials. With no argument it walks
through every platform; with a platform name it asks only for that one.
A blank answer keeps the saved value.

Platforms: manning, pragprog, casa-do-codigo, humble-bundle, leanpub

Examples:
  grimoire config set-credentials
  grimoire config set-credentials humble-bundle`,
	Args:      cobra.MaximumNArgs(1),
	ValidArgs: platformNames,
	RunE:      runSetCredentials,
}

var removeCredentialsCmd = &cobra.Command{
	Use:   "remove-credentials <platform>",
	Short: "Remove the saved credentials of one platform",
	Long: `Removes one platform's credentials from credentials.toml and the OS keychain,
after confirmation. Books already downloaded from it are kept.

Platforms: manning, pragprog, casa-do-codigo, humble-bundle, leanpub`,
	Args:      cobra.ExactArgs(1),
	ValidArgs: platformNames,
	RunE:      runRemoveCredentials,
}

var showConfigCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current configuration",
	RunE:  runShowConfig,
}

var migrateKeychainCmd = &cobra.Command{
	Use:   "migrate-to-keychain",
	Short: "Move plain-text secrets from credentials.toml into the OS keychain",
	Long: `Re-saves your existing credentials, routing sensitive fields (passwords,
Casa do Código order number, Humble Bundle session cookie) to the OS keychain
under the service name "grimoire". After migration, credentials.toml holds only
non-sensitive identifiers (emails).`,
	RunE: runMigrateKeychain,
}

var setConfigCmd = &cobra.Command{
	Use:   "set <key> <value>...",
	Short: "Set a configuration value",
	Long: `Set a configuration value.

Keys:
  library-dir <path>      where books are saved
  formats <fmt...>        preferred formats in order (epub, pdf, mobi)
  delay <seconds>         seconds to wait between requests

Examples:
  grimoire config set library-dir ~/Books
  grimoire config set formats epub pdf
  grimoire config set delay 5`,
	Args: cobra.MinimumNArgs(2),
	RunE: runSetConfig,
}

func init() {
	configCmd.AddCommand(setCredentialsCmd)
	configCmd.AddCommand(removeCredentialsCmd)
	configCmd.AddCommand(showConfigCmd)
	configCmd.AddCommand(setConfigCmd)
	configCmd.AddCommand(migrateKeychainCmd)
}

func runMigrateKeychain(_ *cobra.Command, _ []string) error {
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}
	fallbacks, err := config.SaveCredentials(creds)
	if err != nil {
		return fmt.Errorf("saving credentials: %w", err)
	}
	if len(fallbacks) > 0 {
		ui.Warning("keychain backend unavailable for: " + strings.Join(fallbacks, ", "))
		fmt.Println("  These secrets remained in credentials.toml. Re-run on a desktop session with a running Secret Service to complete the migration.")
		return nil
	}
	ui.Success("Secrets moved to OS keychain. credentials.toml now holds only identifiers.")
	return nil
}

func runSetCredentials(_ *cobra.Command, args []string) error {
	forms := credentialForms
	if len(args) == 1 {
		name, err := resolvePlatformName(args[0])
		if err != nil {
			return err
		}
		forms = []credentialForm{credentialFormFor(name)}
	}

	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	p := terminalPrompter{scanner: bufio.NewScanner(os.Stdin)}
	for i, form := range forms {
		if i > 0 {
			fmt.Println()
		}
		form.fill(p, creds)
	}

	fallbacks, err := config.SaveCredentials(creds)
	if err != nil {
		return fmt.Errorf("saving credentials: %w", err)
	}
	ui.Success("Credentials saved.")
	fmt.Printf("  • non-secret fields → %s/credentials.toml\n", config.Dir())
	if len(fallbacks) > 0 {
		ui.Warning("OS keychain unavailable — the following secrets were written to credentials.toml instead:")
		for _, name := range fallbacks {
			fmt.Printf("    - %s\n", name)
		}
		fmt.Println("  Install/start a keyring (GNOME Keyring, KWallet, etc.) to move them off disk.")
	} else {
		fmt.Println("  • secrets (passwords, order number, session cookie) → OS keychain (service \"grimoire\")")
	}
	return nil
}

func runRemoveCredentials(_ *cobra.Command, args []string) error {
	name, err := resolvePlatformName(args[0])
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}
	removed, err := removeCredentials(terminalPrompter{scanner: bufio.NewScanner(os.Stdin)}, cfg, creds, name)
	if err != nil || !removed {
		return err
	}
	if _, err := config.SaveCredentials(creds); err != nil {
		return fmt.Errorf("saving credentials: %w", err)
	}
	ui.Success(fmt.Sprintf("%s: credentials removed.", name))
	return nil
}

// removeCredentials clears one Platform's Credentials in creds after the user
// confirms, reporting whether anything was cleared (and so needs saving). The
// Local Library is never touched.
func removeCredentials(p prompter, cfg *config.Config, creds *config.Credentials, name string) (bool, error) {
	form := credentialFormFor(name)
	if !form.hasAny(creds) {
		fmt.Printf("%s: no credentials saved\n", name)
		return false, nil
	}
	fmt.Printf("Books already in %s are kept.\n", filepath.Join(cfg.LibraryDir, name))
	answer := strings.ToLower(strings.TrimSpace(p.Line(fmt.Sprintf("Remove the saved %s credentials? [y/N]: ", form.display))))
	if answer != "y" && answer != "yes" {
		fmt.Println("Nothing removed.")
		return false, nil
	}
	form.clear(creds)
	return true, nil
}

// terminalPrompter reads answers from stdin; Hidden turns echo off.
type terminalPrompter struct{ scanner *bufio.Scanner }

func (t terminalPrompter) Line(label string) string { return prompt(t.scanner, label) }

func (terminalPrompter) Hidden(label string) string { return promptPassword(label) }

func runSetConfig(_ *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	key, values := args[0], args[1:]

	switch key {
	case "library-dir":
		if len(values) != 1 {
			return fmt.Errorf("library-dir takes exactly one value")
		}
		cfg.LibraryDir = values[0]
	case "formats":
		cfg.Formats = values
	case "delay":
		if len(values) != 1 {
			return fmt.Errorf("delay takes exactly one value")
		}
		n, err := strconv.Atoi(values[0])
		if err != nil || n < 0 {
			return fmt.Errorf("delay must be a non-negative integer, got %q", values[0])
		}
		cfg.DelayBetweenRequests = n
	default:
		return fmt.Errorf("unknown key %q — valid keys: library-dir, formats, delay", key)
	}

	if err := config.SaveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	ui.Success(fmt.Sprintf("config: %s updated", key))
	return nil
}

func runShowConfig(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	ui.Header("Configuration")
	fmt.Printf("  Library dir:    %s\n", cfg.LibraryDir)
	fmt.Printf("  Formats:        %s\n", strings.Join(cfg.Formats, ", "))
	fmt.Printf("  Request delay:  %ds\n", cfg.DelayBetweenRequests)

	fmt.Println()
	ui.Header("Credentials")
	printCred("Manning", creds.Manning.Email)
	printCred("Pragprog", creds.Pragprog.Email)
	printCred("Casa do Código", creds.CasaDoCodigo.Email)
	if creds.HumbleBundle.SessionCookie != "" {
		fmt.Printf("  %-16s session cookie set\n", "Humble Bundle:")
	} else {
		fmt.Printf("  Humble Bundle:  %s\n", ui.Dim("not configured"))
	}
	if creds.Leanpub.Cookie != "" {
		fmt.Printf("  %-16s cookie set\n", "Leanpub:")
	} else {
		fmt.Printf("  %-16s %s\n", "Leanpub:", ui.Dim("not configured"))
	}
	return nil
}

func printCred(name, email string) {
	if email != "" {
		fmt.Printf("  %-16s %s\n", name+":", email)
	} else {
		fmt.Printf("  %-16s %s\n", name+":", ui.Dim("not configured"))
	}
}

func prompt(scanner *bufio.Scanner, label string) string {
	fmt.Print(label)
	scanner.Scan()
	return strings.TrimSpace(scanner.Text())
}

func promptPassword(label string) string {
	fmt.Print(label)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return ""
	}
	return string(b)
}
