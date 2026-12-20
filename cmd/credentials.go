package cmd

import (
	"fmt"
	"strings"

	"github.com/carloslimasis/grimoire/internal/config"
	"github.com/carloslimasis/grimoire/internal/ui"
)

// credentialField is one value the set-credentials wizard asks for.
type credentialField struct {
	label string
	// secret fields are never echoed back: the prompt only says whether a
	// value is saved. Non-secret fields (emails) show the saved value.
	secret bool
	// hidden reads the input without echoing it to the terminal.
	hidden bool
	get    func(*config.Credentials) string
	set    func(*config.Credentials, string)
}

// credentialForm is the set of Credentials one Platform needs. A Platform is
// configured only when every field holds a value.
type credentialForm struct {
	name    string // Platform Name
	display string
	help    []string
	fields  []credentialField
}

// credentialForms lists one form per Platform, in platformNames order.
var credentialForms = []credentialForm{
	{
		name:    "manning",
		display: "Manning",
		fields: []credentialField{
			{label: "Email", get: func(c *config.Credentials) string { return c.Manning.Email }, set: func(c *config.Credentials, v string) { c.Manning.Email = v }},
			{label: "Password", secret: true, hidden: true, get: func(c *config.Credentials) string { return c.Manning.Password }, set: func(c *config.Credentials, v string) { c.Manning.Password = v }},
		},
	},
	{
		name:    "pragprog",
		display: "Pragprog",
		fields: []credentialField{
			{label: "Email", get: func(c *config.Credentials) string { return c.Pragprog.Email }, set: func(c *config.Credentials, v string) { c.Pragprog.Email = v }},
			{label: "Password", secret: true, hidden: true, get: func(c *config.Credentials) string { return c.Pragprog.Password }, set: func(c *config.Credentials, v string) { c.Pragprog.Password = v }},
		},
	},
	{
		name:    "casa-do-codigo",
		display: "Casa do Código",
		help:    []string{"(password is your order number from your first purchase)"},
		fields: []credentialField{
			{label: "Email", get: func(c *config.Credentials) string { return c.CasaDoCodigo.Email }, set: func(c *config.Credentials, v string) { c.CasaDoCodigo.Email = v }},
			{label: "Order number", secret: true, get: func(c *config.Credentials) string { return c.CasaDoCodigo.OrderNumber }, set: func(c *config.Credentials, v string) { c.CasaDoCodigo.OrderNumber = v }},
		},
	},
	{
		name:    "humble-bundle",
		display: "Humble Bundle",
		help: []string{
			"Session cookie: log into humblebundle.com, then in DevTools →",
			"Application → Cookies find the one named `ory_session_…` and paste",
			"its Name AND Value joined by `=` (e.g. `ory_session_abc123=MTc…`).",
			"The Value alone won't work: the name differs per account.",
		},
		fields: []credentialField{
			{label: "Session cookie", secret: true, get: func(c *config.Credentials) string { return c.HumbleBundle.SessionCookie }, set: func(c *config.Credentials, v string) { c.HumbleBundle.SessionCookie = v }},
		},
	},
	{
		name:    "leanpub",
		display: "Leanpub",
		help: []string{
			"Cookie: log into leanpub.com, open DevTools → Application → Cookies →",
			"leanpub.com, and paste the cookies as `name1=value1; name2=value2`.",
		},
		fields: []credentialField{
			{label: "Cookie", secret: true, get: func(c *config.Credentials) string { return c.Leanpub.Cookie }, set: func(c *config.Credentials, v string) { c.Leanpub.Cookie = v }},
		},
	},
}

// credentialFormFor returns the form of a canonical Platform Name.
func credentialFormFor(name string) credentialForm {
	for _, f := range credentialForms {
		if f.name == name {
			return f
		}
	}
	panic("no credential form for platform " + name) // platformNames and credentialForms out of sync
}

// hasAny reports whether any of the form's fields holds a value.
func (f credentialForm) hasAny(c *config.Credentials) bool {
	for _, field := range f.fields {
		if field.get(c) != "" {
			return true
		}
	}
	return false
}

// complete reports whether every field of the form holds a value.
func (f credentialForm) complete(c *config.Credentials) bool {
	for _, field := range f.fields {
		if field.get(c) == "" {
			return false
		}
	}
	return true
}

// clear empties every field of the form.
func (f credentialForm) clear(c *config.Credentials) {
	for _, field := range f.fields {
		field.set(c, "")
	}
}

// prompter reads the wizard's answers. Line echoes the input; Hidden doesn't.
type prompter interface {
	Line(label string) string
	Hidden(label string) string
}

// fill asks for every field of the form. A blank answer keeps the saved value.
// When the answers would leave the Platform half-configured (some fields set,
// others empty), nothing is changed and a warning is printed: a partial
// Platform would only fail later, at sync time.
func (f credentialForm) fill(p prompter, creds *config.Credentials) {
	fmt.Println(ui.Platform(f.display))
	for _, line := range f.help {
		fmt.Println("  " + line)
	}

	before := make([]string, len(f.fields))
	changed := false
	for i, field := range f.fields {
		before[i] = field.get(creds)
		label := "  " + field.label + promptHint(field, before[i]) + ": "
		var answer string
		if field.hidden {
			answer = p.Hidden(label)
		} else {
			answer = p.Line(label)
		}
		if answer = strings.TrimSpace(answer); answer != "" {
			field.set(creds, answer)
			changed = changed || answer != before[i]
		}
	}

	if changed && f.hasAny(creds) && !f.complete(creds) {
		var missing []string
		for i, field := range f.fields {
			if field.get(creds) == "" {
				missing = append(missing, strings.ToLower(field.label))
			}
			field.set(creds, before[i])
		}
		ui.Warning(fmt.Sprintf("%s not saved: %s required", f.display, strings.Join(missing, " and ")+" is"))
	}
}

// promptHint describes the saved value next to a field's label.
func promptHint(field credentialField, saved string) string {
	switch {
	case saved == "":
		return " (blank to skip)"
	case field.secret:
		return " [saved] (blank to keep)"
	default:
		return " [" + saved + "] (blank to keep)"
	}
}
