package tui

import "testing"

const sampleDiff = `diff --git a/main.go b/main.go
index 1234567..89abcde 100644
--- a/main.go
+++ b/main.go
@@ -10,6 +10,7 @@ func main() {
 	setup()
-	oldCall()
+	newCall()
+	extraCall()
 	teardown()
@@ -40,3 +41,3 @@ func other() {
-	gone()
+	added()
 	rest()`

func TestParseUnifiedDiffNumbersLines(t *testing.T) {
	d := parseUnifiedDiff(sampleDiff)

	if d.Added != 3 || d.Removed != 2 {
		t.Errorf("added=%d removed=%d, want 3 and 2", d.Added, d.Removed)
	}
	if len(d.HunkStarts) != 2 {
		t.Fatalf("found %d hunks, want 2", len(d.HunkStarts))
	}

	// The first content row after the first hunk header is context at 10/10.
	first := d.Lines[d.HunkStarts[0]+1]
	if first.Kind != diffContext || first.OldLine != 10 || first.NewLine != 10 {
		t.Errorf("first context row = %+v, want context at 10/10", first)
	}

	// A removed row carries an old number only; an added row a new number only.
	removed := d.Lines[d.HunkStarts[0]+2]
	if removed.Kind != diffRemoved || removed.OldLine != 11 || removed.NewLine != 0 {
		t.Errorf("removed row = %+v, want old=11 new=0", removed)
	}
	added := d.Lines[d.HunkStarts[0]+3]
	if added.Kind != diffAdded || added.NewLine != 11 || added.OldLine != 0 {
		t.Errorf("added row = %+v, want new=11 old=0", added)
	}

	// Numbering resumes from the second hunk's header, not from the first.
	secondCtx := d.Lines[d.HunkStarts[1]+1]
	if secondCtx.OldLine != 40 {
		t.Errorf("second hunk starts at old line %d, want 40", secondCtx.OldLine)
	}
}

func TestParseUnifiedDiffMarksMetadata(t *testing.T) {
	d := parseUnifiedDiff(sampleDiff)

	for _, want := range []struct {
		row  int
		kind diffLineKind
	}{
		{0, diffMeta},       // diff --git
		{1, diffMeta},       // index
		{2, diffFileHeader}, // ---
		{3, diffFileHeader}, // +++
	} {
		if got := d.Lines[want.row].Kind; got != want.kind {
			t.Errorf("row %d kind = %v, want %v (%q)", want.row, got, want.kind, d.Lines[want.row].Text)
		}
	}
}

func TestParseUnifiedDiffHandlesEmptyAndGarbage(t *testing.T) {
	if got := parseUnifiedDiff(""); len(got.Lines) != 0 {
		t.Errorf("empty diff produced %d lines", len(got.Lines))
	}

	// A malformed header must not panic or drop the rest of the diff.
	d := parseUnifiedDiff("@@ nonsense @@\n context\n+added")
	if len(d.Lines) != 3 {
		t.Errorf("got %d lines from a malformed diff, want 3", len(d.Lines))
	}
	if d.Added != 1 {
		t.Errorf("added=%d, want 1", d.Added)
	}
}

func TestHunkMotions(t *testing.T) {
	d := parseUnifiedDiff(sampleDiff)
	first, second := d.HunkStarts[0], d.HunkStarts[1]

	if got := d.hunkAfter(0); got != first {
		t.Errorf("hunkAfter(0) = %d, want %d", got, first)
	}
	if got := d.hunkAfter(first); got != second {
		t.Errorf("hunkAfter(first) = %d, want %d", got, second)
	}
	if got := d.hunkAfter(second); got != -1 {
		t.Errorf("hunkAfter(last) = %d, want -1", got)
	}
	if got := d.hunkBefore(second); got != first {
		t.Errorf("hunkBefore(second) = %d, want %d", got, first)
	}
	if got := d.hunkBefore(first); got != -1 {
		t.Errorf("hunkBefore(first) = %d, want -1", got)
	}
}

func TestBuildSplitDiff(t *testing.T) {
	d := parseUnifiedDiff(sampleDiff)
	if len(d.SplitLines) == 0 {
		t.Fatal("expected split lines to be generated")
	}
	if len(d.SplitHunkStarts) != 2 {
		t.Fatalf("expected 2 split hunk starts, got %d", len(d.SplitHunkStarts))
	}

	// First row in first hunk after header should be context "setup()"
	ctxRow := d.SplitLines[d.SplitHunkStarts[0]+1]
	if ctxRow.LeftKind != diffContext || ctxRow.RightKind != diffContext {
		t.Errorf("expected context row on both sides, got left=%v right=%v", ctxRow.LeftKind, ctxRow.RightKind)
	}
	if ctxRow.LeftLineNum != 10 || ctxRow.RightLineNum != 10 {
		t.Errorf("expected line 10 on both sides, got left=%d right=%d", ctxRow.LeftLineNum, ctxRow.RightLineNum)
	}

	// Next row should align oldCall() with newCall()
	modRow := d.SplitLines[d.SplitHunkStarts[0]+2]
	if modRow.LeftKind != diffRemoved || modRow.RightKind != diffAdded {
		t.Errorf("expected removed and added paired, got left=%v right=%v", modRow.LeftKind, modRow.RightKind)
	}
	if modRow.LeftText != "\toldCall()" || modRow.RightText != "\tnewCall()" {
		t.Errorf("unexpected texts: left=%q right=%q", modRow.LeftText, modRow.RightText)
	}

	// Next row should have blank on left and extraCall() on right
	extraRow := d.SplitLines[d.SplitHunkStarts[0]+3]
	if extraRow.LeftKind != diffContext && extraRow.LeftLineNum != 0 {
		t.Errorf("expected empty left side, got %v line %d", extraRow.LeftKind, extraRow.LeftLineNum)
	}
	if extraRow.RightKind != diffAdded || extraRow.RightText != "\textraCall()" {
		t.Errorf("expected extraCall() added on right, got %v %q", extraRow.RightKind, extraRow.RightText)
	}
}

func TestSplitHunkMotions(t *testing.T) {
	d := parseUnifiedDiff(sampleDiff)
	first, second := d.SplitHunkStarts[0], d.SplitHunkStarts[1]

	if got := d.splitHunkAfter(-1); got != first {
		t.Errorf("splitHunkAfter(-1) = %d, want %d", got, first)
	}
	if got := d.splitHunkAfter(first); got != second {
		t.Errorf("splitHunkAfter(first) = %d, want %d", got, second)
	}
	if got := d.splitHunkAfter(second); got != -1 {
		t.Errorf("splitHunkAfter(second) = %d, want -1", got)
	}
	if got := d.splitHunkBefore(second); got != first {
		t.Errorf("splitHunkBefore(second) = %d, want %d", got, first)
	}
	if got := d.splitHunkBefore(first); got != -1 {
		t.Errorf("splitHunkBefore(first) = %d, want -1", got)
	}
}

func TestExpandDiffTabs(t *testing.T) {
	if got := expandDiffTabs("\t\t[InlineData(\"CreateAccount\")]\r", 4); got != "        [InlineData(\"CreateAccount\")]" {
		t.Errorf("expandDiffTabs = %q", got)
	}
	if got := expandDiffTabs("a\tb", 4); got != "a   b" {
		t.Errorf("tab stop alignment failed: %q", got)
	}
}

func TestParseHunkHeader(t *testing.T) {
	r, ctx := parseHunkHeader("@@ -8,7 +8,6 @@ public sealed class AccountPublicApiCatalogTests")
	if r != "@@ -8,7 +8,6 @@" {
		t.Errorf("range = %q, want @@ -8,7 +8,6 @@", r)
	}
	if ctx != "public sealed class AccountPublicApiCatalogTests" {
		t.Errorf("context = %q", ctx)
	}
}

func TestComputeInlineDiff(t *testing.T) {
	oldSpans, newSpans := computeInlineDiff(
		`[InlineData("BlockAccount")]`,
		`[InlineData("UnblockAccount")]`,
	)
	var oldEmph, newEmph string
	for _, s := range oldSpans {
		if s.Emphasized {
			oldEmph += s.Text
		}
	}
	for _, s := range newSpans {
		if s.Emphasized {
			newEmph += s.Text
		}
	}
	if oldEmph != "B" || newEmph != "Unb" {
		t.Errorf("inline diff emphasized old=%q new=%q, want B and Unb", oldEmph, newEmph)
	}
}

