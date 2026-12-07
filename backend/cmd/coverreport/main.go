// Command coverreport measures the API server's business-logic coverage (NFR-11.2): it reads
// one or more Go coverage profiles, merges them block by block (a block run by any profile is
// covered), keeps the packages whose import path matches -pkgs (by default the usecase and
// domain packages of internal/), and prints the statements and coverage of each and their
// total. It exits 1 when the total is below -min. `make cover` and CI run it.
//
//	go run ./cmd/coverreport -min 70 -md coverage.md unit.out integration.out
//
// Go measures statements, not lines; statements are the measure used for NFR-11.2's "lines"
// (docs/hardening-audit.md, section 2).
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// DefaultPackages matches the business-logic packages: internal/<module>/usecase and
// internal/<module>/domain.
const DefaultPackages = `/internal/[^/]+/(usecase|domain)$`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "coverreport:", err)
		os.Exit(1)
	}
}

// errBelow is returned, after the report is printed, when the total is under the minimum.
var errBelow = errors.New("coverage below the minimum")

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("coverreport", flag.ContinueOnError)
	minPct := fs.Float64("min", 0, "fail when the total is below this percentage")
	pkgs := fs.String("pkgs", DefaultPackages, "regular expression the packages' import paths must match")
	md := fs.String("md", "", "also write the report as a Markdown table to this file")
	title := fs.String("title", "Business-logic coverage", "the report's heading")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("usage: coverreport [-min N] [-pkgs regexp] [-md file] PROFILE [PROFILE]")
	}
	match, err := regexp.Compile(*pkgs)
	if err != nil {
		return fmt.Errorf("-pkgs: %w", err)
	}
	blocks := map[string]block{}
	for _, name := range fs.Args() {
		if err := readProfile(name, blocks); err != nil {
			return err
		}
	}
	rows, total := summarize(blocks, match)
	if len(rows) == 0 {
		return fmt.Errorf("no package matches %q in the profiles", *pkgs)
	}
	fmt.Fprint(out, text(rows, total))
	if *md != "" {
		if err := os.WriteFile(*md, []byte(markdown(*title, rows, total, *minPct)), 0o600); err != nil {
			return err
		}
	}
	if pct := total.percent(); pct < *minPct {
		return fmt.Errorf("%w: %.1f%% of %d statements, minimum %.1f%% (NFR-11.2)", errBelow, pct, total.statements, *minPct)
	}
	return nil
}

// block is one code block of a profile: its statements, and whether any run executed it.
type block struct {
	pkg        string
	statements int
	covered    bool
}

// readProfile adds a profile's blocks to blocks. A line is
// "file.go:startLine.startCol,endLine.endCol statements count" after the "mode:" line.
func readProfile(name string, blocks map[string]block) error {
	f, err := os.Open(name) //nolint:gosec // a profile the developer or CI names on the command line
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return parse(name, f, blocks)
}

func parse(name string, r io.Reader, blocks map[string]block) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || (n == 1 && strings.HasPrefix(line, "mode:")) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return fmt.Errorf("%s:%d: not a coverage line", name, n)
		}
		file, _, ok := strings.Cut(fields[0], ":")
		if !ok {
			return fmt.Errorf("%s:%d: no position", name, n)
		}
		stmts, err1 := strconv.Atoi(fields[1])
		count, err2 := strconv.ParseInt(fields[2], 10, 64)
		if err1 != nil || err2 != nil || stmts < 0 || count < 0 {
			return fmt.Errorf("%s:%d: bad counts", name, n)
		}
		b := blocks[fields[0]]
		b.pkg, b.statements = path.Dir(file), stmts
		b.covered = b.covered || count > 0
		blocks[fields[0]] = b
	}
	return sc.Err()
}

// row is one package's measure.
type row struct {
	pkg                 string
	statements, covered int
}

func (r row) percent() float64 {
	if r.statements == 0 {
		return 100
	}
	return 100 * float64(r.covered) / float64(r.statements)
}

// summarize adds up the blocks of the matching packages, by package in path order, and in all.
func summarize(blocks map[string]block, match *regexp.Regexp) ([]row, row) {
	byPkg := map[string]*row{}
	for _, b := range blocks {
		if !match.MatchString(b.pkg) {
			continue
		}
		r := byPkg[b.pkg]
		if r == nil {
			r = &row{pkg: b.pkg}
			byPkg[b.pkg] = r
		}
		r.statements += b.statements
		if b.covered {
			r.covered += b.statements
		}
	}
	rows := make([]row, 0, len(byPkg))
	total := row{pkg: "total"}
	for _, r := range byPkg {
		rows = append(rows, *r)
		total.statements += r.statements
		total.covered += r.covered
	}
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.pkg, b.pkg) })
	return rows, total
}

// short is the package's path from internal/ on.
func short(pkg string) string {
	if i := strings.Index(pkg, "/internal/"); i >= 0 {
		return pkg[i+len("/internal/"):]
	}
	return pkg
}

func text(rows []row, total row) string {
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%-28s %6d statements %6.1f%%\n", short(r.pkg), r.statements, r.percent())
	}
	fmt.Fprintf(&b, "%-28s %6d statements %6.1f%% (%d packages)\n", "TOTAL", total.statements, total.percent(), len(rows))
	return b.String()
}

func markdown(title string, rows []row, total row, minPct float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n| Package (`internal/…`) | Statements | Covered |\n| --- | ---: | ---: |\n", title)
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %d | %.1f%% |\n", short(r.pkg), r.statements, r.percent())
	}
	fmt.Fprintf(&b, "| **Total (%d packages)** | **%d** | **%.1f%%** |\n", len(rows), total.statements, total.percent())
	if minPct > 0 {
		verdict := "met"
		if total.percent() < minPct {
			verdict = "**not met**"
		}
		fmt.Fprintf(&b, "\nNFR-11.2 minimum %.0f%%: %s.\n", minPct, verdict)
	}
	return b.String()
}
