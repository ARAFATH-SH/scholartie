package main

import (
	"fmt"
	"os"
	"strings"
)

// The generated blocks of docs/evaluation.md (slice 28). Each lies between two marker lines;
// make eval (and make eval-venues, make eval-judge-score for theirs) replaces only what is
// between them, so the hand-written text around them stays as it is.
const (
	blockSummary  = "summary"
	blockPeople   = "people-quality"
	blockProjects = "projects-quality"
	blockSearch   = "search-quality"
	blockVenues   = "venues-quality"
	blockSpeed    = "speed"
	blockJudged   = "judged"
)

func blockBegin(name string) string {
	return "<!-- eval:" + name + ":begin (written by make eval; do not edit by hand) -->"
}

func blockEnd(name string) string { return "<!-- eval:" + name + ":end -->" }

// replaceBlocks puts each section of blocks between its markers in text. A block whose
// markers are missing is added at the end. It refuses a block whose markers are broken (one
// without the other, in the wrong order or twice), before changing anything.
func replaceBlocks(text string, blocks map[string]string) (string, error) {
	for _, name := range sortedKeys(blocks) {
		beginPrefix := "<!-- eval:" + name + ":begin"
		end := blockEnd(name)
		nb, ne := strings.Count(text, beginPrefix), strings.Count(text, end)
		section := strings.TrimRight(blocks[name], "\n") + "\n"
		switch {
		case nb == 0 && ne == 0:
			text = strings.TrimRight(text, "\n") + "\n\n" + blockBegin(name) + "\n" + section + end + "\n"
		case nb == 1 && ne == 1:
			i := strings.Index(text, beginPrefix)
			j := strings.Index(text, end)
			if j < i {
				return "", fmt.Errorf("block %s: its end marker comes before its begin marker", name)
			}
			lineEnd := strings.IndexByte(text[i:], '\n')
			if lineEnd < 0 || i+lineEnd > j {
				return "", fmt.Errorf("block %s: its begin marker must be a line of its own", name)
			}
			text = text[:i] + blockBegin(name) + "\n" + section + text[j:]
		default:
			return "", fmt.Errorf("block %s has %d begin and %d end markers; fix them by hand", name, nb, ne)
		}
	}
	return text, nil
}

// writeBlocks replaces blocks in the Markdown file at path.
func writeBlocks(path string, blocks map[string]string) error {
	b, err := os.ReadFile(path) //nolint:gosec // the -write path the developer named
	if err != nil {
		return err
	}
	text, err := replaceBlocks(string(b), blocks)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(text), 0o644) //nolint:gosec // a document in the repository
}
