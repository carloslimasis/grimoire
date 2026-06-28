package cmd

import (
	"bufio"
	"fmt"
	"os"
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
	Use:   "set-credentials",
	Short: "Set login credentials for ebook platforms",
	RunE:  runSetCredentials,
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
non-sensitive identifiers (emails, Humble Bundle order keys).`,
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

func runSetCredentials(_ *cobra.Command, _ []string) error {
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}

	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println(ui.Platform("Manning"))
	creds.Manning.Email = prompt(scanner, "  Email (leave blank to skip): ")
	if creds.Manning.Email != "" {
		creds.Manning.Password = promptPassword("  Password: ")
	}

	fmt.Println(ui.Platform("Pragprog"))
	creds.Pragprog.Email = prompt(scanner, "  Email (leave blank to skip): ")
	if creds.Pragprog.Email != "" {
		creds.Pragprog.Password = promptPassword("  Password: ")
	}

	fmt.Println(ui.Platform("Casa do Código"))
	fmt.Println("  (password is your order number from your first purchase)")
	creds.CasaDoCodigo.Email = prompt(scanner, "  Email (leave blank to skip): ")
	if creds.CasaDoCodigo.Email != "" {
		creds.CasaDoCodigo.OrderNumber = prompt(scanner, "  Order number: ")
	}

	fmt.Println(ui.Platform("Humble Bundle"))
	fmt.Println("  Enter order keys one per line (blank line to finish):")
	var keys []string
	for {
		key := prompt(scanner, "  Order key: ")
		if key == "" {
			break
		}
		keys = append(keys, key)
	}
	if len(keys) > 0 {
		creds.HumbleBundle.OrderKeys = keys
	}
	fmt.Println("  Session cookie: log into humblebundle.com, then in DevTools →")
	fmt.Println("  Application → Cookies copy the value of `_simpleauth_sess`.")
	cookie := prompt(scanner, "  Session cookie (blank to keep current): ")
	if cookie != "" {
		creds.HumbleBundle.SessionCookie = cookie
	}

	fmt.Println(ui.Platform("Leanpub"))
	fmt.Println("  Cookie: log into leanpub.com, open DevTools → Application → Cookies →")
	fmt.Println("  leanpub.com, and paste the cookies as `name1=value1; name2=value2`.")
	leanpubCookie := prompt(scanner, "  Cookie (blank to keep current): ")
	if leanpubCookie != "" {
		creds.Leanpub.Cookie = leanpubCookie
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
	if len(creds.HumbleBundle.OrderKeys) > 0 || creds.HumbleBundle.SessionCookie != "" {
		cookieStatus := "no session cookie"
		if creds.HumbleBundle.SessionCookie != "" {
			cookieStatus = "session cookie set"
		}
		fmt.Printf("  Humble Bundle:  %d order key(s), %s\n", len(creds.HumbleBundle.OrderKeys), cookieStatus)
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
