package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replaceBlocks swaps what is between each block's markers, keeps every byte outside them,
// adds a missing block at the end and refuses broken markers before changing anything.
func TestReplaceBlocks(t *testing.T) {
	doc := "# Evaluation\n\nHand-written intro.\n\n" +
		blockBegin("summary") + "\nold summary\n" + blockEnd("summary") + "\n\n" +
		"## People\n\nMethod, by hand.\n\n" +
		"<!-- eval:people-quality:begin (an older marker text) -->\nold table\nmore\n" + blockEnd("people-quality") + "\n" +
		"\n**Reading.** Kept as written.\n"

	got, err := replaceBlocks(doc, map[string]string{"summary": "new summary\n\n\n", "people-quality": "new table"})
	if err != nil {
		t.Fatal(err)
	}
	want := "# Evaluation\n\nHand-written intro.\n\n" +
		blockBegin("summary") + "\nnew summary\n" + blockEnd("summary") + "\n\n" +
		"## People\n\nMethod, by hand.\n\n" +
		blockBegin("people-quality") + "\nnew table\n" + blockEnd("people-quality") + "\n" +
		"\n**Reading.** Kept as written.\n"
	if got != want {
		t.Errorf("replace:\n%s\nwant:\n%s", got, want)
	}

	// Running it again changes nothing.
	again, err := replaceBlocks(got, map[string]string{"summary": "new summary", "people-quality": "new table"})
	if err != nil || again != got {
		t.Errorf("second run changed the document: %v\n%s", err, again)
	}

	// A missing block goes at the end.
	added, err := replaceBlocks("# Doc\n\nText.\n\n", map[string]string{"judged": "P@10 = 0.5"})
	if err != nil || added != "# Doc\n\nText.\n\n"+blockBegin("judged")+"\nP@10 = 0.5\n"+blockEnd("judged")+"\n" {
		t.Errorf("add: %q, %v", added, err)
	}

	for name, broken := range map[string]string{
		"end only":   "x\n" + blockEnd("summary") + "\n",
		"begin only": blockBegin("summary") + "\nx\n",
		"reversed":   blockEnd("summary") + "\n" + blockBegin("summary") + "\n",
		"twice":      blockBegin("summary") + "\n" + blockEnd("summary") + "\n" + blockBegin("summary") + "\n" + blockEnd("summary") + "\n",
		"same line":  blockBegin("summary") + " x " + blockEnd("summary") + "\n",
	} {
		if _, err := replaceBlocks(broken, map[string]string{"summary": "s"}); err == nil {
			t.Errorf("%s: a broken block was accepted", name)
		}
	}
	// A broken second block leaves the file untouched.
	path := filepath.Join(t.TempDir(), "evaluation.md")
	orig := blockBegin("summary") + "\nold\n" + blockEnd("summary") + "\n" + blockEnd("speed") + "\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeBlocks(path, map[string]string{"summary": "new", "speed": "fast"}); err == nil {
		t.Error("writeBlocks accepted a broken block")
	}
	if b, _ := os.ReadFile(path); string(b) != orig { //nolint:gosec // a file in the test's own temporary folder
		t.Errorf("the file changed after a refused write: %q", b)
	}
	if !strings.Contains(blockBegin("x"), "do not edit by hand") {
		t.Error("the begin marker should say it is generated")
	}
}
