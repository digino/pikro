package config

import "testing"

func TestLoginPageMode(t *testing.T) {
	tests := []struct {
		name string
		lp   *LoginPageSettings
		want string
	}{
		{"no Pikro page", nil, ""},
		{"code", &LoginPageSettings{LoginMode: "code"}, "code"},
		{"password", &LoginPageSettings{LoginMode: "password"}, "password"},
		{"legacy voucher design", &LoginPageSettings{Template: "voucher"}, "code"},
		{"legacy card design", &LoginPageSettings{Template: "card"}, "password"},
		{"saved with neither", &LoginPageSettings{Title: "OKLM"}, "code"},
	}
	for _, tt := range tests {
		if got := tt.lp.Mode(); got != tt.want {
			t.Errorf("%s: Mode() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
