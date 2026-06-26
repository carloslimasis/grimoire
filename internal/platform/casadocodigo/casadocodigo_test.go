package casadocodigo

import "testing"

func TestExtractLinkDeDownload(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{
			name: "well-formed",
			body: `<html><body><input id="linkDeDownload" value="https://s3.example/file.pdf?sig=abc"/></body></html>`,
			want: "https://s3.example/file.pdf?sig=abc",
		},
		{
			name: "attributes in different order",
			body: `<input type="hidden" id="linkDeDownload" value="https://s3.example/x.epub"/>`,
			want: "https://s3.example/x.epub",
		},
		{
			name: "missing element returns empty",
			body: `<html><body>Parabéns! Sem campo.</body></html>`,
			want: "",
		},
		{
			name: "element without value attribute returns empty",
			body: `<input id="linkDeDownload"/>`,
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractLinkDeDownload(tt.body); got != tt.want {
				t.Errorf("extractLinkDeDownload = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsFormatLabel(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"pdf", true},
		{"PDF", true},
		{"epub", true},
		{"mobi", true},
		{"download", true},
		{"Rust Funcional", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isFormatLabel(tt.in); got != tt.want {
			t.Errorf("isFormatLabel(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestAppendUnique(t *testing.T) {
	got := appendUnique([]string{"a", "b"}, "c")
	if len(got) != 3 || got[2] != "c" {
		t.Fatalf("expected [a b c], got %v", got)
	}

	got = appendUnique([]string{"a", "b"}, "b")
	if len(got) != 2 {
		t.Fatalf("expected duplicate to be skipped, got %v", got)
	}

	got = appendUnique(nil, "x")
	if len(got) != 1 || got[0] != "x" {
		t.Fatalf("expected [x], got %v", got)
	}
}

func TestAbsoluteURL(t *testing.T) {
	tests := []struct {
		name, base, ref, want string
	}{
		{
			"relative href against jsessionid base",
			"https://biblioteca.casadocodigo.com.br/painel;jsessionid=ABC",
			"/download/123/pdf",
			"https://biblioteca.casadocodigo.com.br/download/123/pdf",
		},
		{
			"absolute href ignores base",
			"https://biblioteca.casadocodigo.com.br/painel",
			"https://other.example/file.epub",
			"https://other.example/file.epub",
		},
		{
			"empty ref returns base",
			"https://biblioteca.casadocodigo.com.br/painel",
			"",
			"https://biblioteca.casadocodigo.com.br/painel",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := absoluteURL(tt.base, tt.ref); got != tt.want {
				t.Errorf("absoluteURL(%q, %q) = %q, want %q", tt.base, tt.ref, got, tt.want)
			}
		})
	}
}
