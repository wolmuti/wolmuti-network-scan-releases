package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"unscan/internal/server"
)

// TestTranslations stops a version that is not translated completely.
func TestTranslations(t *testing.T) {
	texts := map[string]map[string]string{}
	for _, l := range server.Languages {
		b, err := webFiles.ReadFile("web/lang/" + l + ".json")
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(l, err)
		}
		texts[l] = m
		if termsTexts()[l] == "" {
			t.Error("licence missing in", l)
		}
	}
	args := regexp.MustCompile(`\{\d\}`)
	shape := func(s string) string {
		a := args.FindAllString(s, -1)
		slices.Sort(a)
		return strings.Join(a, "") + map[bool]string{true: "<"}[strings.HasPrefix(s, " ")] + map[bool]string{true: ">"}[strings.HasSuffix(s, " ")]
	}
	it := texts["it"]
	for l, m := range texts {
		for k, v := range it {
			if l == "en" && strings.HasPrefix(k, "error.") {
				continue // the messages are already in English
			}
			if m[k] == "" {
				t.Errorf("%s: %s missing", l, k)
			} else if shape(m[k]) != shape(v) {
				t.Errorf("%s: %s: %q does not match %q", l, k, m[k], v)
			}
		}
		for k := range m {
			if it[k] == "" {
				t.Errorf("%s: %s unknown", l, k)
			}
		}
	}

	// Manuals: the same chapters, sections and pictures in every language.
	parts := regexp.MustCompile(`<(h[123]|img|li|tr|div)\b`)
	outline := func(l string) string {
		b, err := os.ReadFile("docs/manual/" + l + ".html")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(parts.FindAllString(string(b), -1), "")
	}
	for _, l := range server.Languages {
		if outline(l) != outline("it") {
			t.Errorf("the %s manual does not have the same parts as the Italian one", l)
		}
	}
	// News of this version, in the changelog.
	number, _ := os.ReadFile("VERSION")
	news, _ := os.ReadFile("CHANGELOG.md")
	if n := strings.Count(string(news), "\n### "+strings.TrimSpace(string(number))+"\n"); n != len(server.Languages) {
		t.Errorf("CHANGELOG.md describes this version in %d languages", n)
	}

	b, err := os.ReadFile("internal/server/export.go")
	if err != nil {
		t.Fatal(err)
	}
	goCode := string(b)
	used := map[string]bool{}
	call := regexp.MustCompile(`\bt\('([^']+)'`)
	table := regexp.MustCompile(`\], '(\w+)'|/[a-z]*, '(\w+)'\]`)
	files, _ := fs.Glob(webFiles, "web/*.js")
	for _, f := range files {
		b, _ := webFiles.ReadFile(f)
		for _, m := range call.FindAllStringSubmatch(string(b), -1) {
			if m[1] == "error." || m[1] == "scanner.stop" && f == "web/i18n.js" {
				continue
			}
			if used[m[1]] = true; it[m[1]] == "" {
				t.Errorf("%s: %s has no text", f, m[1])
			}
		}
		if f == "web/i18n.js" {
			for _, m := range table.FindAllStringSubmatch(string(b), -1) {
				used["error."+m[1]+m[2]] = true
			}
		}
	}
	for k := range it {
		if strings.HasPrefix(k, "export.") && strings.Contains(goCode, `"`+k+`"`) {
			continue
		}
		if !used[k] && !strings.HasPrefix(k, "type.") && !strings.HasPrefix(k, "profile.") {
			t.Errorf("%s is not used", k)
		}
	}
}

// TestComponents keeps the list shown in the program equal to what it holds.
func TestComponents(t *testing.T) {
	b, err := licenses.ReadFile("licenses/components.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []struct{ Name, Version, Author, Licence, Origin string }
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	have := map[string]string{}
	for _, c := range list {
		if c.Name == "" || c.Version == "" || c.Author == "" || c.Licence == "" || c.Origin == "" {
			t.Errorf("incomplete: %+v", c)
		}
		have[c.Name] = c.Version
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	texts, _ := licenses.ReadFile("licenses/go-modules.txt")
	for _, m := range regexp.MustCompile(`(?m)^\t(\S+) v(\S+)`).FindAllStringSubmatch(string(mod), -1) {
		if have[m[1]] != m[2] {
			t.Errorf("%s: %q in the list, %q in go.mod", m[1], have[m[1]], m[2])
		}
		if !strings.Contains(string(texts), m[1]+" v"+m[2]) {
			t.Errorf("licence of %s %s missing", m[1], m[2])
		}
	}
	if m := regexp.MustCompile(`(?m)^go (\S+)`).FindStringSubmatch(string(mod)); have["Go"] != m[1] {
		t.Error("version of Go")
	}
	js, _ := webFiles.ReadFile("web/support.js")
	files, _ := licenses.ReadDir("licenses")
	for _, f := range files {
		if n, ok := strings.CutSuffix(f.Name(), ".txt"); ok && !strings.Contains(string(js), "'"+n+"'") {
			t.Errorf("%s is not shown in the program", f.Name())
		}
	}
}
