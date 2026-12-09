//go:build !windows

package main

import "testing"

func TestTerminalLocalePrecedence(t *testing.T) {
	t.Setenv("PORTPEEK_LANG", "")
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LC_ALL", "")
	if got := detectLanguage(); got != "zh-CN" {
		t.Fatalf("LANG: got %s", got)
	}
	t.Setenv("LC_MESSAGES", "en_US.UTF-8")
	if got := detectLanguage(); got != "en" {
		t.Fatalf("LC_MESSAGES: got %s", got)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	if got := detectLanguage(); got != "zh-CN" {
		t.Fatalf("LC_ALL: got %s", got)
	}
	t.Setenv("PORTPEEK_LANG", "en")
	if got := detectLanguage(); got != "en" {
		t.Fatalf("PORTPEEK_LANG: got %s", got)
	}
}
