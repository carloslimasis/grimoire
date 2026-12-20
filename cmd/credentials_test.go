package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/carloslimasis/grimoire/internal/config"
)

// fakePrompter answers prompts from a queue and records every label it saw.
type fakePrompter struct {
	answers []string
	labels  []string
}

func (f *fakePrompter) next(label string) string {
	f.labels = append(f.labels, label)
	if len(f.answers) == 0 {
		return ""
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}

func (f *fakePrompter) Line(label string) string   { return f.next(label) }
func (f *fakePrompter) Hidden(label string) string { return f.next(label) }

func TestResolvePlatformName(t *testing.T) {
	for _, arg := range []string{"manning", "Casa-Do-Codigo", "LEANPUB"} {
		if _, err := resolvePlatformName(arg); err != nil {
			t.Errorf("resolvePlatformName(%q): %v", arg, err)
		}
	}
	got, _ := resolvePlatformName("Humble-Bundle")
	if got != "humble-bundle" {
		t.Errorf("got %q, want the canonical name", got)
	}
	_, err := resolvePlatformName("manninng")
	if err == nil {
		t.Fatal("want error for an unknown platform")
	}
	for _, name := range platformNames {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not list %q", err, name)
		}
	}
	if _, err := resolvePlatformName("humble"); err == nil {
		t.Error("aliases must not resolve")
	}
}

func TestPlatformNameListsAgree(t *testing.T) {
	specs := platformSpecs(context.Background(), &config.Credentials{})
	if len(specs) != len(platformNames) || len(credentialForms) != len(platformNames) {
		t.Fatalf("platformNames=%d specs=%d forms=%d, want equal", len(platformNames), len(specs), len(credentialForms))
	}
	for i, name := range platformNames {
		if specs[i].name != name || credentialForms[i].name != name {
			t.Errorf("[%d] platformNames=%q spec=%q form=%q", i, name, specs[i].name, credentialForms[i].name)
		}
	}
}

func TestCredentialFormComplete_matchesSyncConfigured(t *testing.T) {
	// A form filled with a value in every field must count as configured for
	// sync, and an empty one must not.
	creds := &config.Credentials{}
	for _, form := range credentialForms {
		for _, field := range form.fields {
			field.set(creds, "x")
		}
	}
	for _, spec := range platformSpecs(context.Background(), creds) {
		if !spec.configured {
			t.Errorf("%s: filled form is not configured for sync", spec.name)
		}
	}
}

func TestFill_blankKeepsSavedValues(t *testing.T) {
	creds := &config.Credentials{Manning: config.PlatformCredentials{Email: "a@x.com", Password: "pw"}}
	p := &fakePrompter{answers: []string{"", ""}}
	credentialFormFor("manning").fill(p, creds)
	if creds.Manning.Email != "a@x.com" || creds.Manning.Password != "pw" {
		t.Errorf("creds = %+v, want unchanged", creds.Manning)
	}
}

func TestFill_updatesOnlyAnsweredFields(t *testing.T) {
	creds := &config.Credentials{Pragprog: config.PlatformCredentials{Email: "a@x.com", Password: "pw"}}
	p := &fakePrompter{answers: []string{"b@x.com", ""}}
	credentialFormFor("pragprog").fill(p, creds)
	if creds.Pragprog.Email != "b@x.com" || creds.Pragprog.Password != "pw" {
		t.Errorf("creds = %+v, want new email and kept password", creds.Pragprog)
	}
}

func TestFill_newPlatform(t *testing.T) {
	creds := &config.Credentials{}
	p := &fakePrompter{answers: []string{"a@x.com", "12345"}}
	credentialFormFor("casa-do-codigo").fill(p, creds)
	if creds.CasaDoCodigo.Email != "a@x.com" || creds.CasaDoCodigo.OrderNumber != "12345" {
		t.Errorf("creds = %+v", creds.CasaDoCodigo)
	}
}

func TestFill_incompleteNewPlatformIsNotSaved(t *testing.T) {
	creds := &config.Credentials{}
	p := &fakePrompter{answers: []string{"a@x.com", ""}}
	credentialFormFor("manning").fill(p, creds)
	if creds.Manning.Email != "" || creds.Manning.Password != "" {
		t.Errorf("creds = %+v, want nothing saved for a half-filled platform", creds.Manning)
	}
}

func TestFill_secretsAreNeverShown(t *testing.T) {
	creds := &config.Credentials{
		Manning:      config.PlatformCredentials{Email: "a@x.com", Password: "s3cret-pw"},
		HumbleBundle: config.HumbleCredentials{SessionCookie: "ory_session_x=s3cret-cookie"},
	}
	p := &fakePrompter{}
	credentialFormFor("manning").fill(p, creds)
	credentialFormFor("humble-bundle").fill(p, creds)
	all := strings.Join(p.labels, "\n")
	if strings.Contains(all, "s3cret") {
		t.Errorf("prompt labels leak a secret:\n%s", all)
	}
	if !strings.Contains(all, "a@x.com") {
		t.Errorf("prompt labels should show the saved email:\n%s", all)
	}
	if !strings.Contains(all, "[saved]") {
		t.Errorf("prompt labels should mark saved secrets:\n%s", all)
	}
}

func TestRemoveCredentials(t *testing.T) {
	cfg := &config.Config{LibraryDir: t.TempDir()}
	saved := func() *config.Credentials {
		return &config.Credentials{
			Manning: config.PlatformCredentials{Email: "a@x.com", Password: "pw"},
			Leanpub: config.LeanpubCredentials{Cookie: "c=1"},
		}
	}

	t.Run("confirmed clears only that platform", func(t *testing.T) {
		creds := saved()
		removed, err := removeCredentials(&fakePrompter{answers: []string{"y"}}, cfg, creds, "manning")
		if err != nil || !removed {
			t.Fatalf("removed=%v err=%v", removed, err)
		}
		if creds.Manning != (config.PlatformCredentials{}) {
			t.Errorf("manning = %+v, want cleared", creds.Manning)
		}
		if creds.Leanpub.Cookie != "c=1" {
			t.Errorf("leanpub was touched: %+v", creds.Leanpub)
		}
	})

	t.Run("default answer keeps everything", func(t *testing.T) {
		creds := saved()
		removed, err := removeCredentials(&fakePrompter{answers: []string{""}}, cfg, creds, "manning")
		if err != nil || removed {
			t.Fatalf("removed=%v err=%v, want nothing removed", removed, err)
		}
		if creds.Manning.Email != "a@x.com" {
			t.Errorf("manning = %+v, want kept", creds.Manning)
		}
	})

	t.Run("nothing saved does not ask", func(t *testing.T) {
		p := &fakePrompter{}
		removed, err := removeCredentials(p, cfg, saved(), "pragprog")
		if err != nil || removed {
			t.Fatalf("removed=%v err=%v", removed, err)
		}
		if len(p.labels) != 0 {
			t.Errorf("asked %v, want no confirmation", p.labels)
		}
	})
}
