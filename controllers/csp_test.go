package controllers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The admin Content-Security-Policy (middleware.ApplySecurityHeaders) only
// allows scripts from our own origin. Inline event handlers and inline
// <script> blocks are silently blocked by the browser, so a reintroduced
// onclick="..." would leave a dead button rather than fail loudly. These
// tests catch that at build time instead.

var (
	// onclick=, onchange=, ... as an HTML attribute, in either quote style
	inlineHandler = regexp.MustCompile(`(?i)\son[a-z]+\s*=\s*["'\\]`)
	scriptTag     = regexp.MustCompile(`(?is)<script\b([^>]*)>`)
	hasSrc        = regexp.MustCompile(`(?i)\ssrc\s*=`)
	jsonType      = regexp.MustCompile(`(?i)\stype\s*=\s*"application/json"`)
)

func readSources(t *testing.T, pattern string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatalf("error globbing %s: %v", pattern, err)
	}
	if len(paths) == 0 {
		t.Fatalf("no files matched %s", pattern)
	}
	files := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("error reading %s: %v", p, err)
		}
		files[p] = string(b)
	}
	return files
}

func lineOf(content string, offset int) int {
	return strings.Count(content[:offset], "\n") + 1
}

func TestTemplatesHaveNoInlineScript(t *testing.T) {
	for path, content := range readSources(t, filepath.Join("..", "templates", "*.html")) {
		for _, loc := range inlineHandler.FindAllStringIndex(content, -1) {
			t.Errorf("%s:%d: inline event handler %q is blocked by the CSP; bind it in the page's JS instead",
				path, lineOf(content, loc[0]), strings.TrimSpace(content[loc[0]:loc[1]]))
		}
		for _, m := range scriptTag.FindAllStringSubmatchIndex(content, -1) {
			attrs := content[m[2]:m[3]]
			if !hasSrc.MatchString(attrs) && !jsonType.MatchString(attrs) {
				t.Errorf("%s:%d: inline <script> is blocked by the CSP; move it to a .js file or pass data via a type=\"application/json\" block",
					path, lineOf(content, m[0]))
			}
		}
	}
}

func TestAppScriptsHaveNoInlineHandlers(t *testing.T) {
	for path, content := range readSources(t, filepath.Join("..", "static", "js", "src", "app", "*.js")) {
		for _, loc := range inlineHandler.FindAllStringIndex(content, -1) {
			t.Errorf("%s:%d: markup with an inline event handler %q is blocked by the CSP; use a class/data attribute and a delegated listener instead",
				path, lineOf(content, loc[0]), strings.TrimSpace(content[loc[0]:loc[1]]))
		}
	}
}
