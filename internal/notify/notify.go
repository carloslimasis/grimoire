// Package notify posts a one-line summary to an external channel at the end
// of a sync run.
//
// The package treats the channel as opaque: it accepts a URL, POSTs the
// message body to it, and returns. v1 only knows ntfy.sh, where the URL is
// the full topic endpoint and the message body becomes the notification
// text. The channel is addressed by URL (not a typed enum) so a future
// Pushover/Telegram/email backend can be added without changing this
// signature.
package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Priority is a coarse hint to the notification channel about how loud the
// message should be. ntfy.sh maps Low to the "quiet" priority (no sound,
// no vibration on phones) and Default to its 3/5 default. Sync runs use
// Low when nothing changed so the user can mute the boring weekly ticks
// without losing the loud ones that report new books or failures.
type Priority int

const (
	PriorityDefault Priority = iota
	PriorityLow
)

// Sender posts messages to a configured channel. An empty channel makes
// every Send a silent no-op, which is the default state and the path
// taken when notifications are not configured.
type Sender struct {
	channel string
	client  *http.Client
}

// New returns a Sender bound to the given channel URL. An empty channel
// is valid and yields a Sender whose Send is a no-op.
func New(channel string) *Sender {
	return &Sender{
		channel: strings.TrimSpace(channel),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// Enabled reports whether the Sender has a channel configured.
func (s *Sender) Enabled() bool { return s.channel != "" }

// Send posts msg to the configured channel. An empty channel is a silent
// no-op (returns nil) so callers can unconditionally invoke Send without
// gating on configuration. A non-empty channel that fails the request
// returns an error; the caller decides whether to surface it as a
// warning or escalate.
func (s *Sender) Send(ctx context.Context, msg string, priority Priority) error {
	if s.channel == "" {
		return nil
	}
	if msg == "" {
		return errors.New("notify: empty message")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.channel, strings.NewReader(msg))
	if err != nil {
		return fmt.Errorf("building notification request: %w", err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Title", "grimoire sync")
	if header := priority.ntfyHeader(); header != "" {
		req.Header.Set("Priority", header)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("posting to notification channel: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 400 {
		return fmt.Errorf("notification channel returned status %d", resp.StatusCode)
	}
	return nil
}

// ntfyHeader maps the coarse priority hint to ntfy.sh's numeric scale.
// Empty string means "do not set the header" — let ntfy use its default.
func (p Priority) ntfyHeader() string {
	if p == PriorityLow {
		return "low"
	}
	return ""
}
