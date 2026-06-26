// Package secret stores per-account sensitive values in the OS keychain
// (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows).
//
// All entries are scoped under the "grimoire" service. When the keychain is
// unavailable — typically headless SSH sessions without a running Secret
// Service / DBus — Get returns ErrUnavailable and the caller is expected to
// fall back to the plain-text credentials.toml.
package secret

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const service = "grimoire"

// ErrNotFound is returned by Get when no secret is stored for the account.
var ErrNotFound = keyring.ErrNotFound

// ErrUnavailable is returned when the OS keychain backend can't be reached
// (e.g., no DBus session). Callers should fall back to file-based storage.
var ErrUnavailable = errors.New("keychain backend unavailable")

// Get returns the secret stored for account, or ErrNotFound / ErrUnavailable.
func Get(account string) (string, error) {
	v, err := keyring.Get(service, account)
	if err == nil {
		return v, nil
	}
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return "", ErrUnavailable
}

// Set stores value under account. Returns ErrUnavailable when the backend
// can't be reached.
func Set(account, value string) error {
	if err := keyring.Set(service, account, value); err != nil {
		return ErrUnavailable
	}
	return nil
}

// Delete removes the entry for account. Missing entries are treated as success.
func Delete(account string) error {
	err := keyring.Delete(service, account)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return ErrUnavailable
}

// Store abstracts the OS keychain so callers can inject an in-memory
// implementation in tests. The default OSStore delegates to the package-level
// Get/Set/Delete helpers, which means tests can drive Save/Load logic without
// touching the real keychain (which is unavailable on CI and headless boxes).
type Store interface {
	Get(account string) (string, error)
	Set(account, value string) error
	Delete(account string) error
}

// OSStore is the production Store implementation, backed by the OS keychain.
type OSStore struct{}

func (OSStore) Get(account string) (string, error) { return Get(account) }
func (OSStore) Set(account, value string) error    { return Set(account, value) }
func (OSStore) Delete(account string) error        { return Delete(account) }
