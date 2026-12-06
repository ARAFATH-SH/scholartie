package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mod = "github.com/x/app/internal/"

// NFR-11.2: profiles merge by block, only usecase and domain packages count, and the total
// decides the exit.
func TestReport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// social/usecase: 10 statements, 4 run by the unit tests, 6 more by the integration tests.
	// event/domain: 5 statements, none run. platform/httpx is not business logic.
	unit := write("unit.out", "mode: atomic\n"+
		mod+"social/usecase/feed.go:1.1,2.2 4 3\n"+
		mod+"social/usecase/feed.go:3.1,4.2 6 0\n"+
		mod+"event/domain/venue.go:1.1,2.2 5 0\n"+
		mod+"platform/httpx/x.go:1.1,2.2 100 0\n")
	integ := write("integ.out", "mode: atomic\n"+
		mod+"social/usecase/feed.go:1.1,2.2 4 0\n"+
		mod+"social/usecase/feed.go:3.1,4.2 6 7\n"+
		mod+"event/domain/venue.go:1.1,2.2 5 0\n")

	var out strings.Builder
	if err := run([]string{unit}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "social/usecase") || !strings.Contains(out.String(), "TOTAL                            15 statements   26.7% (2 packages)") ||
		strings.Contains(out.String(), "httpx") {
		t.Errorf("unit report:\n%s", out.String())
	}

	md := filepath.Join(dir, "report.md")
	out.Reset()
	err := run([]string{"-min", "70", "-md", md, unit, integ}, &out)
	if !errors.Is(err, errBelow) || !strings.Contains(err.Error(), "66.7%") {
		t.Errorf("merged 10 of 15 against 70%%: %v\n%s", err, out.String())
	}
	b, _ := os.ReadFile(md) //nolint:gosec // the test's own temporary file
	if !strings.Contains(string(b), "| social/usecase | 10 | 100.0% |") || !strings.Contains(string(b), "**not met**") {
		t.Errorf("markdown:\n%s", b)
	}
	if err := run([]string{"-min", "66", unit, integ}, &out); err != nil {
		t.Errorf("66%%: %v", err)
	}

	for name, args := range map[string][]string{
		"no profile":       nil,
		"missing file":     {filepath.Join(dir, "none.out")},
		"bad line":         {write("bad.out", "mode: set\nnot a line\n")},
		"bad counts":       {write("neg.out", "mode: set\n"+mod+"a/usecase/a.go:1.1,2.2 x 1\n")},
		"nothing matching": {write("other.out", "mode: set\n"+mod+"platform/a/a.go:1.1,2.2 1 1\n")},
		"bad pattern":      {"-pkgs", "(", unit},
	} {
		if err := run(args, &out); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
