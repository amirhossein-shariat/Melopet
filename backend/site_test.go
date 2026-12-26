package main

import (
	"strings"
	"testing"
)

func TestSitePageIsBuiltIn(t *testing.T) {
	page, err := siteFiles.ReadFile("site/index.html")
	if err != nil || !strings.Contains(string(page), "ملوپت") {
		t.Fatalf("site page missing: %v", err)
	}
}
