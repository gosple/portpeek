package main

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Existing UI fixtures assert the original Simplified Chinese text.
	uiLanguage = "zh-CN"
	os.Exit(m.Run())
}

func TestLanguageOverride(t *testing.T) {
	for _, tc := range []struct{ locale, want string }{
		{"en", "en"}, {"en-US", "en"}, {"zh-CN", "zh-CN"},
		{"zh_Hans_CN.UTF-8", "zh-CN"}, {"ZH", "zh-CN"},
		{"C.UTF-8", "en"}, {"fr_FR", "en"}, {"zhx", "en"},
	} {
		t.Setenv("PORTPEEK_LANG", tc.locale)
		if got := detectLanguage(); got != tc.want {
			t.Errorf("PORTPEEK_LANG=%q: got %q, want %q", tc.locale, got, tc.want)
		}
	}
}
