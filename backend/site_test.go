package main

import (
	"strings"
	"testing"
)

func TestSitePagesAreBuiltIn(t *testing.T) {
	for name, want := range map[string]string{
		"site/index.html":   "۰۹۲۱۲۳۰۴۳۷۸",
		"site/account.html": "account.js",
		"site/account.js":   "/api/melopet/auth/request-code",
		"site/style.css":    "Vazirmatn",
	} {
		file, err := siteFiles.ReadFile(name)
		if err != nil || !strings.Contains(string(file), want) {
			t.Fatalf("%s missing or incomplete: %v", name, err)
		}
	}
}
