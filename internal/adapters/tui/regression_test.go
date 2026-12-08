package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

func TestCherryPickDoneIsDispatched(t *testing.T) {
	m := Model{repos: []domain.Repository{{Name: "repo", Path: "/tmp", Committing: true}}}
	m.Update(cherryPickDoneMsg{index: 0, hash: "abc1234", output: "ok"})

	if m.repos[0].Committing {
		t.Error("cherry-pick left the repo marked as committing")
	}
	if m.statusMsg == "" {
		t.Error("cherry-pick produced no status message")
	}
}

func TestRevertDoneIsDispatched(t *testing.T) {
	m := Model{repos: []domain.Repository{{Name: "repo", Path: "/tmp", Committing: true}}}
	m.Update(revertDoneMsg{index: 0, hash: "abc1234", output: "ok"})

	if m.repos[0].Committing {
		t.Error("revert left the repo marked as committing")
	}
	if m.statusMsg == "" {
		t.Error("revert produced no status message")
	}
}

func TestSearchAcceptsJAndK(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.pushOverlay(OverlaySearch)
	m.searchInput.Focus()

	for _, r := range []rune{'j', 'k'} {
		m.handleSearchKeys(keyText(string(r)))
	}

	if got := m.searchInput.Value(); got != "jk" {
		t.Errorf("search input = %q, want %q", got, "jk")
	}
}

func TestPushAllReportsErrors(t *testing.T) {
	m := Model{repos: []domain.Repository{{Name: "a"}, {Name: "b"}}}
	m.Update(pushAllDoneMsg{results: []PushResult{
		{Index: 0, Name: "a"},
		{Index: 1, Name: "b", Err: errFake{}},
	}})

	if !strings.Contains(m.statusMsg, "1 errors") {
		t.Errorf("status = %q, want it to report the failure", m.statusMsg)
	}
}

func TestRebaseEnterAsksForConfirmation(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.repos = []domain.Repository{{Name: "repo", Path: "/tmp"}}
	m.setDetailView(DetailRebase)
	m.rebaseItems = []domain.RebaseItem{{Hash: "abc1234", Action: "pick", Message: "x"}}

	m.handleRebaseKeys(tea.KeyPressMsg{Code: tea.KeyEnter})

	if !m.showConfirmModal() {
		t.Fatal("enter executed the rebase without a confirmation modal")
	}
	if m.confirmModalAction != "execute_rebase" {
		t.Errorf("confirm action = %q, want %q", m.confirmModalAction, "execute_rebase")
	}
}

type errFake struct{}

func (errFake) Error() string { return "boom" }

// Search and tag assignment render inside the dashboard. If they were treated
// as frame-replacing overlays the view would go blank while they are open.
func TestInlineOverlaysKeepTheDashboardVisible(t *testing.T) {
	for _, tc := range []struct {
		name    string
		overlay Overlay
	}{
		{"search", OverlaySearch},
		{"tag assign", OverlayTagAssign},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewModel("/tmp", 0, nil)
			m.showSplash = false
			m.repos = []domain.Repository{{Name: "repo", Path: "/tmp/repo", Branch: "main"}}
			m.invalidateFilterCache()
			m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})
			m.pushOverlay(tc.overlay)

			view := m.render()

			if !strings.Contains(view, "repo") {
				t.Errorf("dashboard not rendered while %s is open:\n%s", tc.name, view)
			}
		})
	}
}

// Overlays stack: the innermost one owns the keyboard, and closing it hands
// control back to the one beneath.
func TestOverlayStackUnwinds(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.pushOverlay(OverlayTagAssign)
	m.pushOverlay(OverlayInput)

	if top, _ := m.topOverlay(); top != OverlayInput {
		t.Fatalf("top overlay = %v, want OverlayInput", top)
	}

	m.popOverlay()

	if top, ok := m.topOverlay(); !ok || top != OverlayTagAssign {
		t.Fatalf("top overlay after pop = %v (open=%v), want OverlayTagAssign", top, ok)
	}
	if !m.tagAssignModal() || m.inputMode() {
		t.Error("accessors disagree with the stack")
	}
}

func TestCountedMotionMovesByCount(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	for i := range 10 {
		m.repos = append(m.repos, domain.Repository{
			Name: string(rune('a' + i)),
			Path: "/tmp/" + string(rune('a'+i)),
		})
	}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	// "4j"
	m.handleNormalKeys(tea.KeyPressMsg{Code: '4', Text: "4"})
	if m.cursor != 0 {
		t.Fatalf("the count digit moved the cursor to %d; it should only be buffered", m.cursor)
	}
	m.handleNormalKeys(tea.KeyPressMsg{Code: 'j', Text: "j"})

	if m.cursor != 4 {
		t.Errorf("cursor = %d after 4j, want 4", m.cursor)
	}
	if !m.pending.empty() {
		t.Error("the pending count survived the motion")
	}
}

func TestGPrefixSequences(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.cursor = 1

	// A lone "g" is a prefix and must not act on its own.
	m.handleNormalKeys(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if m.pending.prefix != "g" {
		t.Fatalf("pending prefix = %q, want \"g\"", m.pending.prefix)
	}
	if m.cursor != 1 {
		t.Error("a lone g moved the cursor")
	}

	m.handleNormalKeys(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if m.cursor != 0 {
		t.Errorf("cursor = %d after gg, want 0", m.cursor)
	}

	// "gl" toggles the graph, which "g" alone used to do.
	before := m.viewGraph
	m.handleNormalKeys(tea.KeyPressMsg{Code: 'g', Text: "g"})
	m.handleNormalKeys(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.viewGraph == before {
		t.Error("gl did not toggle the graph view")
	}
}

func TestJumpToAttentionSkipsCleanRepositories(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{
		{Name: "clean-a", Path: "/a"},
		{Name: "clean-b", Path: "/b"},
		{Name: "dirty-c", Path: "/c", IsDirty: true},
		{Name: "clean-d", Path: "/d"},
		{Name: "behind-e", Path: "/e", Behind: 2},
	}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	m.jumpToAttention(1, 1)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want the dirty repository at 2", m.cursor)
	}

	m.jumpToAttention(1, 1)
	if m.cursor != 4 {
		t.Errorf("cursor = %d, want the behind repository at 4", m.cursor)
	}

	// Wraps around rather than stopping at the end.
	m.jumpToAttention(1, 1)
	if m.cursor != 2 {
		t.Errorf("cursor = %d after wrapping, want 2", m.cursor)
	}
}

func TestJumpListReturnsToPreviousRepository(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	for i := range 20 {
		m.repos = append(m.repos, domain.Repository{
			Name: string(rune('a' + i)),
			Path: "/tmp/" + string(rune('a'+i)),
		})
	}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	m.handleCursorMove(10)
	origin := m.cursor
	m.handleCursorMove(-8)

	if m.cursor == origin {
		t.Fatal("the second motion did not move the cursor")
	}

	m.jumpTo(-1)
	if m.cursor != origin {
		t.Errorf("cursor = %d after ctrl+o, want %d", m.cursor, origin)
	}
}

func TestRelativeNumberGutter(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.cfg.RelativeNumber = false
	if got := m.repoGutter(3); got != "" {
		t.Errorf("gutter = %q with relative numbers off, want empty", got)
	}

	m.cfg.RelativeNumber = true
	m.cursor = 5

	if got := stripANSI(m.repoGutter(5)); strings.TrimSpace(got) != "6" {
		t.Errorf("cursor row = %q, want the absolute number 6", got)
	}
	if got := stripANSI(m.repoGutter(9)); strings.TrimSpace(got) != "4" {
		t.Errorf("row 9 = %q, want distance 4", got)
	}
	if got := stripANSI(m.repoGutter(1)); strings.TrimSpace(got) != "4" {
		t.Errorf("row 1 = %q, want distance 4", got)
	}
}

func TestPaletteRunsCommandByPrefix(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{
		{Name: "clean", Path: "/a"},
		{Name: "dirty", Path: "/b", IsDirty: true},
	}
	m.invalidateFilterCache()

	m.runPaletteCommand(":filter dirty")

	if m.statusFilter != FilterDirty {
		t.Errorf("statusFilter = %v, want FilterDirty", m.statusFilter)
	}
	if got := len(m.filteredRepos()); got != 1 {
		t.Errorf("filtered repositories = %d, want 1", got)
	}
}

func TestPaletteRejectsUnknownCommand(t *testing.T) {
	m := NewModel("/tmp", 0, nil)

	m.runPaletteCommand(":nope")

	if !strings.Contains(m.statusMsg, "Unknown command") {
		t.Errorf("status = %q, want an unknown-command message", m.statusMsg)
	}
}

func TestPaletteReportsAmbiguousPrefix(t *testing.T) {
	m := NewModel("/tmp", 0, nil)

	// "p" matches pull-all, push-all.
	m.runPaletteCommand(":p")

	if !strings.Contains(m.statusMsg, "Ambiguous") {
		t.Errorf("status = %q, want an ambiguity message", m.statusMsg)
	}
}

func TestPaletteTabCompletes(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.openPalette()
	m.paletteInput.SetValue("relative")

	m.handlePaletteKeys(tea.KeyPressMsg{Code: tea.KeyTab})

	if got := m.paletteInput.Value(); !strings.HasPrefix(got, "relativenumber") {
		t.Errorf("completed to %q, want relativenumber", got)
	}
}

func TestPaletteEscapeClosesWithoutRunning(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.openPalette()
	m.paletteInput.SetValue("quit")

	m.handlePaletteKeys(tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.paletteOpen() {
		t.Error("escape left the palette open")
	}
	if m.quitting {
		t.Error("escape ran the highlighted command")
	}
}

// Lip Gloss v2 counts the border and padding inside Width. The panel and modal
// renderers depend on that, so a regression would silently narrow every frame.
func TestPanelsFillTheirRequestedWidth(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.width = 120
	m.height = 40

	panel := m.renderTitledPanel(40, 6, "Title", "body", true, ui.ColorCyan)
	for i, line := range strings.Split(panel, "\n") {
		if got := lipgloss.Width(line); got != 40 {
			t.Errorf("panel line %d width = %d, want 40: %q", i, got, stripANSI(line))
		}
	}

	modal := m.renderCenteredModal("a short line")
	for i, line := range strings.Split(modal, "\n") {
		if got := lipgloss.Width(line); got != m.width {
			t.Errorf("modal line %d width = %d, want %d", i, got, m.width)
		}
	}
}

func TestPanelBordersAlign(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	lines := strings.Split(stripANSI(m.renderTitledPanel(30, 5, "T", "x", false, ui.ColorCyan)), "\n")

	if len(lines) != 5 {
		t.Fatalf("panel has %d lines, want 5", len(lines))
	}
	for i, line := range lines {
		runes := []rune(line)
		last := runes[len(runes)-1]
		if last != '╮' && last != '│' && last != '╯' {
			t.Errorf("line %d does not end on the right border: %q", i, line)
		}
	}
}

func TestJumpListForwardDoesNotGoBackwards(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.repos = []domain.Repository{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}}
	m.invalidateFilterCache()

	m.cursor = 0
	m.recordJump()
	m.cursor = 1

	// Nothing has been jumped back to, so forward has nowhere to go.
	m.jumpTo(1)
	if m.cursor != 1 {
		t.Errorf("ctrl+i moved the cursor to %d with no forward history", m.cursor)
	}
	if !strings.Contains(m.statusMsg, "newest") {
		t.Errorf("status = %q, want it to report being at the newest jump", m.statusMsg)
	}

	// Going back and forward again returns to where it started.
	m.jumpTo(-1)
	if m.cursor != 0 {
		t.Fatalf("ctrl+o moved to %d, want 0", m.cursor)
	}
	m.jumpTo(1)
	if m.cursor != 1 {
		t.Fatalf("ctrl+i moved to %d, want 1", m.cursor)
	}
}

func TestSpacebarWorksInTagAndStatusFilterModals(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{
		{Name: "a", Path: "/a", Tags: []string{"backend"}},
		{Name: "b", Path: "/b", IsDirty: true},
	}
	m.invalidateFilterCache()

	// Tag Filter modal: Space (Bubble Tea v2 KeySpace -> "space") must toggle tag selection.
	m.toggleTagFilter()
	m.handleTagFilterKeys(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !m.tagModalSelections[0] {
		t.Fatal("expected spacebar to toggle tag selection in Tag Filter modal")
	}
	m.handleTagFilterKeys(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.tagFilterActive || len(m.tagFilter) != 1 || m.tagFilter[0] != "backend" {
		t.Fatalf("expected active tag filter [backend], got active=%v tags=%v", m.tagFilterActive, m.tagFilter)
	}

	// Re-opening and cancelling Tag Filter must preserve existing active filter.
	m.toggleTagFilter()
	m.handleTagFilterKeys(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.tagFilterActive || len(m.tagFilter) != 1 || m.tagFilter[0] != "backend" {
		t.Fatalf("cancelling Tag Filter destroyed active filter: active=%v tags=%v", m.tagFilterActive, m.tagFilter)
	}

	// Status Filter modal: Space must apply the highlighted status filter.
	m.pushOverlay(OverlayStatusFilter)
	m.filterModalCursor = int(FilterDirty)
	m.handleFilterModalKeys(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.statusFilter != FilterDirty {
		t.Fatalf("expected FilterDirty after spacebar, got %v", m.statusFilter)
	}
}

func TestStashEnterOpensFilesInsteadOfPopping(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "a", Path: "/a"}}
	m.activePanel = LogPanel
	m.setDetailView(DetailStashes)
	m.stashes = []domain.StashInfo{{Index: 0, Message: "WIP"}}
	m.stashFiles = []string{"main.go"}

	m.routeKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.showConfirmModal() {
		t.Fatal("Enter in stash view should open stash files, not pop confirmation modal")
	}
	if !m.stashFilesFocus {
		t.Fatal("expected Enter in stash view to focus stash files")
	}
}

func TestCommitWizardCancelAndKeyIsolation(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "a", Path: "/a"}}
	m.activePanel = CommitWizardPanel
	m.commitStep = StepAddOption

	// Normal-mode 'q' must not quit while Commit Wizard is open.
	m.routeKey(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if m.quitting {
		t.Fatal("CommitWizardPanel leaked 'q' to normal mode")
	}

	// Cancelling OverlayInput for commit must reset activePanel and commitStep.
	m.commitStep = StepMessage
	m.pushOverlay(OverlayInput)
	m.inputAction = "commit"
	m.routeKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.activePanel != RepoPanel || m.commitStep != StepAddOption {
		t.Fatalf("expected Commit Wizard reset on Esc, got panel=%v step=%v", m.activePanel, m.commitStep)
	}
}

func TestPaletteEnterRunsHighlightedCursorMatch(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.openPalette()
	m.paletteInput.SetValue("p")
	// Matches for "p": pull-all (0), push-all (1)
	m.paletteCursor = 1

	m.handlePaletteKeys(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.confirmModalAction != "push_all" {
		t.Fatalf("expected highlighted command push_all to run, got action=%q status=%q", m.confirmModalAction, m.statusMsg)
	}
}

func TestStaleAsyncFilesIgnoredAfterRepoSwitch(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{
		{Name: "a", Path: "/a"},
		{Name: "b", Path: "/b"},
	}
	m.cursor = 1 // currently on /b

	m.handleGitFiles(gitFilesMsg{
		repoPath: "/a",
		files:    []domain.FileStatus{{Name: "stale.go"}},
	})
	if len(m.files) != 0 {
		t.Fatalf("stale gitFilesMsg from /a overwrote files for /b: %+v", m.files)
	}
}

func TestBranchDeleteModalGuardsLocalRemoteAndEnter(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "a", Path: "/a"}}
	m.branches = []domain.BranchInfo{{Name: "origin/feat", IsLocal: false, IsRemote: true}}
	m.branchCursor = 0
	m.pushOverlay(OverlayConfirm)
	m.confirmModalAction = "delete_branch_options"

	// Enter and 'l' must be ignored for a remote-only branch.
	m.handleConfirmModalKeys(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.showConfirmModal() {
		t.Fatal("Enter should not confirm delete_branch_options")
	}
	m.handleConfirmModalKeys(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if !m.showConfirmModal() {
		t.Fatal("'l' should be ignored on remote-only branch")
	}
}

func TestRenderHeaderBetweenANSISafeNoPanic(t *testing.T) {
	left := ui.BrandMonoStyle.Render("MonoGit") + " │ " + ui.SubtleStyle.Render("12 repos")
	right := ui.ErrorStyle.Render("✗ Fetch failed for a-very-long-repository-name (see log 'o')")
	for _, w := range []int{20, 35, 50, 80} {
		out := renderHeaderBetween(left, right, w)
		if got := lipgloss.Width(out); got > w {
			t.Errorf("width=%d: renderHeaderBetween overflowed with width %d: %q", w, got, stripANSI(out))
		}
	}
}

func TestSplitDiffPreservesBinaryAndPureRenameNotices(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.splitDiff = true
	m.width = 120
	m.height = 40

	m.parsedDiff = parseUnifiedDiff("diff --git a/logo.png b/logo.png\nBinary files a/logo.png and b/logo.png differ\n")
	binOut := stripANSI(m.renderSplitDiffBody(100))
	if !strings.Contains(binOut, "Binary files a/logo.png and b/logo.png differ") {
		t.Errorf("split diff hid binary notice: %q", binOut)
	}

	m.parsedDiff = parseUnifiedDiff("diff --git a/old.go b/new.go\nsimilarity index 100%\nrename from old.go\nrename to new.go\n")
	renOut := stripANSI(m.renderSplitDiffBody(100))
	if !strings.Contains(renOut, "rename from old.go") || !strings.Contains(renOut, "rename to new.go") {
		t.Errorf("split diff hid pure rename metadata: %q", renOut)
	}
}

func TestTruncatePathLeftRespectsUTF8AndDisplayWidth(t *testing.T) {
	path := "src/日本語/café/arquivo_muito_longo.go"
	got := truncatePathLeft(path, 16)
	if lipgloss.Width(got) > 16 {
		t.Errorf("truncatePathLeft width = %d, want <= 16: %q", lipgloss.Width(got), got)
	}
	if !strings.HasPrefix(got, "…") {
		t.Errorf("expected ellipsis prefix, got %q", got)
	}
}

func TestJumpHunkDoesNotGetStuckNearEOF(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.splitDiff = false
	m.diffViewport.SetWidth(80)
	m.diffViewport.SetHeight(20)
	m.parsedDiff = parseUnifiedDiff("@@ -1,2 +1,2 @@\n-a\n+b\n@@ -10,2 +10,2 @@\n-c\n+d\n")
	m.refreshDiffViewport()

	// All lines fit inside height 20, so YOffset stays 0 -> jumping forward should report "Last hunk".
	m.jumpHunk(1)
	if m.statusMsg != "Last hunk" {
		t.Errorf("expected 'Last hunk' when already at bottom, got %q", m.statusMsg)
	}
}

func TestPaletteSortOrdersByStatusAndName(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{
		{Name: "alpha-clean", Path: "/a"},
		{Name: "beta-dirty", Path: "/b", IsDirty: true},
		{Name: "gamma-conflict", Path: "/c", HasConflicts: true},
		{Name: "delta-behind", Path: "/d", Behind: 2},
	}
	m.invalidateFilterCache()

	m.runPaletteCommand(":sort status")
	got := m.filteredRepos()
	wantOrder := []string{"gamma-conflict", "beta-dirty", "delta-behind", "alpha-clean"}
	for i, want := range wantOrder {
		if got[i].Name != want {
			t.Fatalf("sort status[%d] = %q, want %q (full: %+v)", i, got[i].Name, want, got)
		}
	}

	m.runPaletteCommand(":sort name")
	got = m.filteredRepos()
	if got[0].Name != "alpha-clean" {
		t.Fatalf("sort name[0] = %q, want alpha-clean", got[0].Name)
	}
}

func TestDiffViewerEditorTargetsSelectedFile(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "repo", Path: "/ws/repo"}}
	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.files = []domain.FileStatus{{Name: "internal/app.go", Modified: true}}
	m.fileCursor = 0

	m.handleDiffKeys(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if m.pendingEditorTarget != "/ws/repo/internal/app.go" {
		t.Fatalf("pendingEditorTarget = %q, want /ws/repo/internal/app.go", m.pendingEditorTarget)
	}
}

func TestCtrlCQuitsFromAnyModal(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.pushOverlay(OverlayConfirm)
	m.confirmModalAction = "push"

	_, cmd := m.routeKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !m.quitting || cmd == nil {
		t.Fatal("expected ctrl+c to quit cleanly from confirm modal")
	}
}

func TestExtractHunkPatchSelectsSingleHunk(t *testing.T) {
	raw := "diff --git a/foo.go b/foo.go\n--- a/foo.go\n+++ b/foo.go\n@@ -1,2 +1,2 @@\n-old1\n+new1\n@@ -10,2 +10,2 @@\n-old2\n+new2\n"
	p0 := extractHunkPatch(raw, 0)
	if !strings.Contains(p0, "+new1") || strings.Contains(p0, "+new2") {
		t.Fatalf("hunk 0 patch mismatch:\n%s", p0)
	}
	p1 := extractHunkPatch(raw, 1)
	if !strings.Contains(p1, "+new2") || strings.Contains(p1, "+new1") {
		t.Fatalf("hunk 1 patch mismatch:\n%s", p1)
	}
}

func TestDiffSearchAndWhitespaceToggle(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.splitDiff = false
	m.diffViewport.SetWidth(80)
	m.diffViewport.SetHeight(5)
	m.parsedDiff = parseUnifiedDiff("@@ -1,8 +1,8 @@\n line1\n line2\n line3\n line4\n line5\n+targetNeedle\n line7\n line8\n")
	m.refreshDiffViewport()

	m.diffSearchQuery = "targetneedle"
	m.jumpDiffSearch(1)
	if !strings.Contains(m.statusMsg, "Match 1/1") {
		t.Fatalf("expected Match 1/1, got %q", m.statusMsg)
	}
	if m.diffViewport.YOffset() == 0 {
		t.Fatal("expected diff viewport to scroll to matching line")
	}

	m.handleDiffKeys(tea.KeyPressMsg{Code: 'W', Text: "W"})
	if !m.diffIgnoreWhitespace {
		t.Fatal("expected W to toggle diffIgnoreWhitespace on")
	}
}

func TestConventionalPrefixCycleOnTab(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.pushOverlay(OverlayInput)
	m.inputAction = "commit"
	m.commitInput.SetValue("add login")

	m.handleInputKeys(tea.KeyPressMsg{Code: tea.KeyTab})
	if got := m.commitInput.Value(); got != "feat: add login" {
		t.Fatalf("after 1st Tab = %q, want 'feat: add login'", got)
	}
	m.handleInputKeys(tea.KeyPressMsg{Code: tea.KeyTab})
	if got := m.commitInput.Value(); got != "fix: add login" {
		t.Fatalf("after 2nd Tab = %q, want 'fix: add login'", got)
	}
}

func TestBulkProgressBusyLabel(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.scanning = false
	m.startBulkProgress("Fetching", 42)
	m.bulkProgress.Store(12)

	if got := m.busyLabel(); got != "Fetching 12/42…" {
		t.Fatalf("busyLabel = %q, want 'Fetching 12/42…'", got)
	}
	m.clearBulkProgress()
	if got := m.busyLabel(); got == "Fetching 12/42…" {
		t.Fatal("clearBulkProgress did not clear label")
	}
}

func TestCommitWizardNavigationAndDirectCommitFromFiles(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app", IsDirty: true}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Open commit wizard and move cursor down/up, then press enter on option 0 (Add all)
	m.routeKey(keyPress("c"))
	if m.activePanel != CommitWizardPanel || m.commitWizardCursor != 0 {
		t.Fatalf("expected CommitWizardPanel cursor 0, got panel=%v cursor=%d", m.activePanel, m.commitWizardCursor)
	}
	m.routeKey(keyPress("j"))
	if m.commitWizardCursor != 1 {
		t.Fatalf("expected cursor 1 after j, got %d", m.commitWizardCursor)
	}
	m.routeKey(keyPress("k"))
	if m.commitWizardCursor != 0 {
		t.Fatalf("expected cursor 0 after k, got %d", m.commitWizardCursor)
	}
	_, cmd := m.routeKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || m.commitStep != StepMessage || m.commitMode != CommitModeAll {
		t.Fatalf("expected Enter on option 0 to start CommitModeAll StepMessage, got step=%v mode=%v cmd=%v", m.commitStep, m.commitMode, cmd != nil)
	}

	// Pressing 'c' from DetailFiles with files selected skips StepAddOption and preserves selection
	m.cancelSpecialModes()
	m.setDetailView(DetailFiles)
	m.activePanel = LogPanel
	m.files = []domain.FileStatus{{Name: "a.go", Modified: true}, {Name: "b.go", Modified: true}}
	m.routeKey(keyPress("a"))
	if len(m.selectedFiles()) != 2 {
		t.Fatalf("expected 'a' in DetailFiles to select all 2 files, got %d", len(m.selectedFiles()))
	}
	_, cmd = m.routeKey(keyPress("c"))
	if cmd == nil || m.commitMode != CommitModeSelected || len(m.pendingCommitFiles) != 2 {
		t.Fatalf("expected 'c' from DetailFiles to preserve 2 selected files, got mode=%v pending=%v", m.commitMode, m.pendingCommitFiles)
	}
}

func TestHelpPreservesPreviousPanelAcrossViews(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*Model)
		want  Panel
	}{
		{
			name:  "diff viewer",
			setup: func(m *Model) { m.setDetailView(DetailDiff); m.activePanel = DiffPanel },
			want:  DiffPanel,
		},
		{
			name: "rebase panel",
			setup: func(m *Model) {
				m.setDetailView(DetailRebase)
				m.activePanel = RebasePanel
				m.rebaseItems = []domain.RebaseItem{{Hash: "abc1234", Action: "pick", Message: "init"}}
			},
			want: RebasePanel,
		},
		{
			name:  "log panel",
			setup: func(m *Model) { m.setDetailView(DetailLog); m.activePanel = LogPanel },
			want:  LogPanel,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewModel("/tmp", 0, nil)
			m.showSplash = false
			m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app"}}
			m.invalidateFilterCache()
			m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})
			tc.setup(&m)

			m.routeKey(keyPress("?"))
			if !m.showHelp() {
				t.Fatalf("expected ? to open help in %s", tc.name)
			}
			m.routeKey(tea.KeyPressMsg{Code: tea.KeyEscape})
			if m.showHelp() {
				t.Fatalf("expected esc to close help in %s", tc.name)
			}
			if m.activePanel != tc.want {
				t.Fatalf("after closing help in %s: activePanel = %v, want %v", tc.name, m.activePanel, tc.want)
			}
		})
	}
}

func TestDiffViewerGuardsMutatingKeysWhenInspectingCommit(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app"}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	m.Update(commitShowMsg{repoPath: "/tmp/app", hash: "abc1234", content: "diff --git a/x b/x\n@@ -1 +1 @@\n-old\n+new\n"})
	if m.diffCommitHash != "abc1234" {
		t.Fatalf("expected diffCommitHash=abc1234, got %q", m.diffCommitHash)
	}

	for _, k := range []tea.KeyMsg{tea.KeyPressMsg{Code: tea.KeySpace}, keyPress("s"), keyPress("x"), keyPress("e")} {
		_, cmd := m.routeKey(k)
		if cmd != nil || m.showConfirmModal() {
			t.Fatalf("key %q should be guarded while inspecting a commit (cmd=%v confirm=%v)", k.String(), cmd != nil, m.showConfirmModal())
		}
	}
}

func TestConfigPanelRatioBoundsAndTagCacheInvalidation(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app"}}
	m.invalidateFilterCache()
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Ratio cannot go below minLeftPanelRatio (0.25) in ConfigPanel
	m.activePanel = ConfigPanel
	m.configCursor = configPanelRatioIdx
	m.leftPanelRatio = minLeftPanelRatio
	m.routeKey(keyPress("h"))
	if m.leftPanelRatio < minLeftPanelRatio {
		t.Fatalf("leftPanelRatio dropped below minLeftPanelRatio: %v < %v", m.leftPanelRatio, minLeftPanelRatio)
	}

	// Adding a tag invalidates FilterTagged cache
	m.activePanel = RepoPanel
	m.statusFilter = FilterTagged
	if len(m.filteredRepos()) != 0 {
		t.Fatalf("expected 0 tagged repos before adding tag")
	}
	m.addTagToRepo("/tmp/app", "backend")
	if len(m.filteredRepos()) != 1 {
		t.Fatalf("expected 1 tagged repo after addTagToRepo, got %d", len(m.filteredRepos()))
	}
	m.removeTagFromRepo("/tmp/app", "backend")
	if len(m.filteredRepos()) != 0 {
		t.Fatalf("expected 0 tagged repos after removeTagFromRepo, got %d", len(m.filteredRepos()))
	}
}

func TestIdleSpinnerStopsTickingForBatterySavings(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.scanning = false
	m.detailLoading = false
	m.spinnerActive = true

	// When idle, spinnerTickMsg must stop ticking (nil cmd) and mark spinnerActive=false.
	_, cmd := m.Update(spinnerTickMsg{})
	if cmd != nil {
		t.Fatalf("expected nil cmd when idle on spinnerTickMsg, got non-nil cmd")
	}
	if m.spinnerActive {
		t.Fatal("expected spinnerActive=false when idle")
	}

	// When an async operation starts, Update must automatically restart the spinner.
	m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app"}}
	m.invalidateFilterCache()
	m.repos[0].Fetching = true
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if !m.spinnerActive || cmd == nil {
		t.Fatalf("expected spinner to restart when busy (spinnerActive=%v, cmd=%v)", m.spinnerActive, cmd != nil)
	}
}

func TestStashActionsWorkWhenStashFilesFocused(t *testing.T) {
	m := NewModel("/tmp", 0, nil)
	m.showSplash = false
	m.scanning = false
	m.repos = []domain.Repository{{Name: "app", Path: "/tmp/app"}}
	m.invalidateFilterCache()
	m.setDetailView(DetailStashes)
	m.activePanel = LogPanel
	m.stashes = []domain.StashInfo{{Index: 0, Message: "On main: MonoGit Stash"}}
	m.stashFiles = []string{"a.txt"}
	m.stashFilesFocus = true

	// Pressing 'p' while focused on stash files must prompt to Pop stash, NOT Pull!
	m.routeKey(keyPress("p"))
	if !m.showConfirmModal() || m.confirmModalAction != "pop_stash" {
		t.Fatalf("pressing p in stashFilesFocus got modal=%v action=%q, want pop_stash", m.showConfirmModal(), m.confirmModalAction)
	}
	m.clearConfirmModal()

	// Pressing 'a' must prompt to Apply stash.
	m.routeKey(keyPress("a"))
	if !m.showConfirmModal() || m.confirmModalAction != "apply_stash" {
		t.Fatalf("pressing a in stashFilesFocus got modal=%v action=%q, want apply_stash", m.showConfirmModal(), m.confirmModalAction)
	}
	m.clearConfirmModal()

	// Pressing 'd' must prompt to Drop stash, NOT open Diff viewer.
	m.routeKey(keyPress("d"))
	if !m.showConfirmModal() || m.confirmModalAction != "drop_stash" {
		t.Fatalf("pressing d in stashFilesFocus got modal=%v action=%q, want drop_stash", m.showConfirmModal(), m.confirmModalAction)
	}
}
