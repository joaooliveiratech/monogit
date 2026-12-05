package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

func TestDiffViewerRendersFullScreen(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 32})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{
		{Name: "internal/adapters/tui/view.go", Modified: true},
		{Name: "internal/adapters/tui/palette.go", Untracked: true},
		{Name: "docs/releases/v0.4.0.md", Staged: true},
	}
	m.currentDiff = sampleDiff
	m.parsedDiff = parseUnifiedDiff(sampleDiff)
	m.refreshDiffViewport()

	frame := m.render()
	t.Logf("\n%s", stripANSI(frame))

	lines := strings.Split(frame, "\n")
	if len(lines) != 32 {
		t.Errorf("frame has %d lines, want 32", len(lines))
	}
	if !strings.Contains(stripANSI(lines[len(lines)-1]), "? help") {
		t.Errorf("footer missing: %q", stripANSI(lines[len(lines)-1]))
	}
}

func TestDiffViewerSplitAndUnifiedRender(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 32})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{
		{Name: "src/UserQueryDTO.cs", Modified: true, AddedLines: 10, DeletedLines: 0},
		{Name: "src/OpenApi.cs", Deleted: true, AddedLines: 0, DeletedLines: 55},
	}
	m.currentDiff = sampleDiff
	m.parsedDiff = parseUnifiedDiff(sampleDiff)

	// Test Split mode (default when width >= 100)
	m.splitDiff = true
	m.refreshDiffViewport()
	frameSplit := stripANSI(m.render())
	if !strings.Contains(frameSplit, "[split]") {
		t.Errorf("expected [split] mode indicator in header, got frame:\n%s", frameSplit)
	}
	if !strings.Contains(frameSplit, "+10") {
		t.Errorf("expected stats in file list, got frame:\n%s", frameSplit)
	}

	// Toggle with 'v'
	newM, _ := m.Update(keyPress("v"))
	m = *newM.(*Model)
	if m.splitDiff {
		t.Error("expected splitDiff to be false after 'v' key")
	}

	frameUnified := stripANSI(m.render())
	if !strings.Contains(frameUnified, "[unified]") {
		t.Errorf("expected [unified] mode indicator in header, got frame:\n%s", frameUnified)
	}
}

func TestDiffViewerDeletedOnlyFile(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 30})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{
		{Name: "src/OpenApiConfiguration.cs", Deleted: true, DeletedLines: 55},
	}
	delDiff := `--- a/src/OpenApiConfiguration.cs
+++ /dev/null
@@ -1,3 +0,0 @@
-namespace Users.Api.Configuration;
-public static class OpenApiConfiguration
-{
`
	m.currentDiff = delDiff
	m.parsedDiff = parseUnifiedDiff(delDiff)
	m.splitDiff = true
	m.refreshDiffViewport()

	frame := stripANSI(m.render())
	if !strings.Contains(frame, "File Deleted") {
		t.Errorf("expected 'File Deleted' banner for pure deleted file in split mode, got:\n%s", frame)
	}
	if !strings.Contains(frame, "namespace Users.Api.Configuration") {
		t.Errorf("expected deleted line content in frame, got:\n%s", frame)
	}
}

func TestDiffViewerFileListNoLeftTruncate(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 30})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{
		{Name: "src/Users.Application/Commands/ResetPasswordCommandHandler.cs", Modified: true, AddedLines: 1, DeletedLines: 1},
	}
	m.currentDiff = sampleDiff
	m.parsedDiff = parseUnifiedDiff(sampleDiff)
	m.refreshDiffViewport()

	frame := stripANSI(m.render())
	// Ensure the base filename is NOT truncated from the left with "..tPasswordCommandHandler.cs"
	if strings.Contains(frame, "..tPassword") || strings.Contains(frame, "…tPassword") {
		t.Errorf("file list truncated base filename from the left: %s", frame)
	}
	if !strings.Contains(frame, "ResetPassword") {
		t.Errorf("expected file list to preserve base filename prefix 'ResetPassword', got:\n%s", frame)
	}
}

func TestDiffViewerNoMarginDots(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	width := 120
	height := 32
	m.handleResize(tea.WindowSizeMsg{Width: width, Height: height})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{
		{Name: "src/UserQueryDTO.cs", Modified: true, AddedLines: 10},
	}
	m.currentDiff = sampleDiff
	m.parsedDiff = parseUnifiedDiff(sampleDiff)
	m.splitDiff = true
	m.refreshDiffViewport()

	frame := m.render()
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		w := ansi.StringWidth(l)
		if w > width {
			t.Errorf("line %d width %d exceeds screen width %d: %q", i, w, width, l)
		}
	}
}

func TestDiffViewerSplitWrapsLongLinesWithoutClipping(t *testing.T) {
	longDiff := `diff --git a/AccountPublicApiCatalogTests.cs b/AccountPublicApiCatalogTests.cs
--- a/AccountPublicApiCatalogTests.cs
+++ b/AccountPublicApiCatalogTests.cs
@@ -8,7 +8,6 @@ public sealed class AccountPublicApiCatalogTests
 		[InlineData("CreateAccount")]
 		[InlineData("GetAccountsByHolderIdentifierAsync")]
-		[InlineData("BlockAccount")]
+		[InlineData("UnblockAccountWithReason")]
 		[InlineData("GetPendingAccountBalancesForCustomer")]`

	for _, width := range []int{90, 110, 120, 160} {
		m := NewModel("/tmp", 0, nil)
		m.showSplash = false
		m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
		m.invalidateFilterCache()
		m.handleResize(tea.WindowSizeMsg{Width: width, Height: 30})

		m.setDetailView(DetailDiff)
		m.activePanel = DiffPanel
		m.files = []domain.FileStatus{
			{Name: "AccountPublicApiCatalogTests.cs", Modified: true, AddedLines: 33, DeletedLines: 3},
		}
		m.currentDiff = longDiff
		m.parsedDiff = parseUnifiedDiff(longDiff)
		m.splitDiff = true
		m.diffWrap = true
		m.refreshDiffViewport()

		frame := m.render()
		lines := strings.Split(frame, "\n")
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > width {
				t.Errorf("width=%d line %d exceeds width (%d > %d): %q", width, i, w, width, stripANSI(l))
			}
		}

		plain := stripANSI(frame)
		// Soft wrap preserves full lines on continuation rows (↪) instead of clipping them.
		if !strings.Contains(plain, "↪") {
			t.Errorf("width=%d expected wrapped continuation indicator '↪', got:\n%s", width, plain)
		}
		if !strings.Contains(plain, `")]`) {
			t.Errorf("width=%d expected closing suffix of wrapped line, got:\n%s", width, plain)
		}
	}
}

func TestDiffViewerZoomAndWrapAndHorizontalScroll(t *testing.T) {
	longDiff := `--- a/test.cs
+++ b/test.cs
@@ -1,2 +1,2 @@ class Test
-	var veryLongVariableNameBeforeChange = "alpha-beta-gamma-delta-epsilon-zeta";
+	var veryLongVariableNameAfterChange = "alpha-beta-gamma-delta-epsilon-omega";`

	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "monogit", Path: "/tmp/repo", Branch: "main", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 30})

	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{{Name: "test.cs", Modified: true, AddedLines: 1, DeletedLines: 1}}
	m.currentDiff = longDiff
	m.parsedDiff = parseUnifiedDiff(longDiff)
	m.splitDiff = true
	m.refreshDiffViewport()

	// Toggle sidebar zoom with 'z'
	newM, _ := m.Update(keyPress("z"))
	m = *newM.(*Model)
	if !m.diffHideFiles {
		t.Fatal("expected diffHideFiles=true after 'z'")
	}
	zoomed := stripANSI(m.render())
	if !strings.Contains(zoomed, "[zoom]") {
		t.Errorf("expected [zoom] badge in header when sidebar hidden, got:\n%s", zoomed)
	}
	if strings.Contains(zoomed, "Files (1)") {
		t.Errorf("expected Files sidebar to be hidden in zoom mode")
	}

	// Toggle wrap off with 'w' and pan horizontally with 'l' / 'h' / '0'
	newM, _ = m.Update(keyPress("w"))
	m = *newM.(*Model)
	if m.diffWrap {
		t.Fatal("expected diffWrap=false after 'w'")
	}
	newM, _ = m.Update(keyPress("l"))
	m = *newM.(*Model)
	if m.diffHScroll == 0 {
		t.Fatal("expected diffHScroll > 0 after 'l' in nowrap mode")
	}
	panned := stripANSI(m.render())
	if !strings.Contains(panned, "[+8]") {
		t.Errorf("expected [+8] scroll indicator in header, got:\n%s", panned)
	}
	newM, _ = m.Update(keyPress("0"))
	m = *newM.(*Model)
	if m.diffHScroll != 0 {
		t.Fatalf("expected diffHScroll=0 after '0', got %d", m.diffHScroll)
	}
}

