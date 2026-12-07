package internal_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The product is ScholarTie (docs/decisions.md, 2026-12-07). No text the API or its commands
// produce may say ResearchSphere again: not an email, a notice, a User-Agent or an error. The
// lowercase researchsphere stays in internal identifiers (the Go module path, database and
// bucket names, the sample email domains), which this test leaves alone outside the email
// templates; the email templates may not hold the old name in any form.
var (
	displayName = regexp.MustCompile(`ResearchSphere|Research Sphere`)
	anyCase     = regexp.MustCompile(`(?i)research[\s_-]?sphere`)
	// Tests that check addresses are compared without case use the internal sample domains
	// in mixed case.
	allowedDisplay = regexp.MustCompile(`(Sample|Compare)\.ResearchSphere\.local`)
)

func TestNoOldProductName(t *testing.T) {
	scanned := 0
	for _, dir := range []string{".", filepath.Join("..", "cmd")} {
		fsys := os.DirFS(dir)
		err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || (dir == "." && path == "brand_test.go") {
				return nil
			}
			switch filepath.Ext(path) {
			case ".go", ".html", ".txt", ".tmpl", ".sql", ".json":
			default:
				return nil
			}
			data, err := fs.ReadFile(fsys, path)
			if err != nil {
				return err
			}
			scanned++
			template := strings.Contains(path, "/templates/")
			for i, line := range strings.Split(string(data), "\n") {
				line = allowedDisplay.ReplaceAllString(line, "")
				if displayName.MatchString(line) || (template && anyCase.MatchString(line)) {
					t.Errorf("%s/%s:%d says the old product name: %s", dir, path, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; is the test running from backend/internal?", scanned)
	}
}
