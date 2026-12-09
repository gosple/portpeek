package main

import (
	"os"
	"strings"
)

// The interface and the query that supplies its evidence use one language
// for the lifetime of the process. The Mac app passes its choice to its helper.
var uiLanguage = detectLanguage()

func detectLanguage() string {
	locale := os.Getenv("PORTPEEK_LANG")
	if locale == "" {
		locale = systemUILanguage()
	}
	base := strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(base, "-_.@"); i >= 0 {
		base = base[:i]
	}
	if base == "zh" {
		return "zh-CN"
	}
	return "en"
}

func tr(en, zh string) string {
	if uiLanguage == "zh-CN" {
		return zh
	}
	return en
}
