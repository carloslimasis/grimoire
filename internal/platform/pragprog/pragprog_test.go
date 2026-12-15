package pragprog

import (
	"strings"
	"testing"
)

func TestCheckLoginResult(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		alerts    []string
		wantErr   bool
		wantInErr []string
	}{
		{
			name: "landed on the account page",
			url:  libraryURL,
		},
		{
			name:      "bounced back to login with the site's message",
			url:       loginURL,
			alerts:    []string{"Invalid email or password."},
			wantErr:   true,
			wantInErr: []string{"Invalid email or password.", "grimoire config set-credentials", loginURL},
		},
		{
			name:      "bounced back to login with several alerts",
			url:       loginURL + "?retry=1",
			alerts:    []string{"Too many attempts.", "Try again later."},
			wantErr:   true,
			wantInErr: []string{"Too many attempts. / Try again later."},
		},
		{
			name:      "bounced back to login silently",
			url:       loginURL,
			wantErr:   true,
			wantInErr: []string{"no error message shown", "CAPTCHA"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkLoginResult(tt.url, tt.alerts)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			for _, want := range tt.wantInErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}
