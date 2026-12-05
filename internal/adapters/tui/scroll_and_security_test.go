package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

func TestBranchesListScrollingAndPinnedPreview(t *testing.T) {
	m := mkModel()
	m.width = 120
	m.height = 24
	m.repos = []domain.Repository{{Name: "repo", Path: "/r", Branch: "branch-00"}}
	m.cursor = 0
	m.setDetailView(DetailBranches)
	m.activePanel = LogPanel

	branches := make([]domain.BranchInfo, 50)
	for i := range branches {
		branches[i] = domain.BranchInfo{
			Name:      fmt.Sprintf("feature/branch-%02d", i),
			IsLocal:   true,
			IsRemote:  i%2 == 0,
			IsCurrent: i == 0,
		}
	}
	m.branches = branches

	// Move cursor down to branch 35.
	for range 35 {
		m.handleCursorMove(1)
	}
	if m.branchCursor != 35 {
		t.Fatalf("expected branchCursor=35, got %d", m.branchCursor)
	}

	panel := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if !strings.Contains(panel, "feature/branch-35") {
		t.Fatalf("expected scrolled branch list to show selected branch-35:\n%s", panel)
	}
	if !strings.Contains(panel, "Selected branch") {
		t.Fatalf("expected pinned branch preview to remain visible with 50 branches:\n%s", panel)
	}
	if !strings.Contains(panel, "┃") && !strings.Contains(panel, "│") {
		t.Fatalf("expected scrollbar when branches exceed panel height:\n%s", panel)
	}
	if m.branchScroll == 0 {
		t.Fatalf("expected branchScroll > 0 when cursor is at 35")
	}

	// Jump back to top with gg.
	m.handleJumpTop()
	panelTop := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if m.branchCursor != 0 || m.branchScroll != 0 {
		t.Fatalf("expected cursor=0 and scroll=0 after jump top, got cursor=%d scroll=%d", m.branchCursor, m.branchScroll)
	}
	if !strings.Contains(panelTop, "feature/branch-00") {
		t.Fatalf("expected branch-00 visible after jump top:\n%s", panelTop)
	}
}

func TestStashesConflictsRebaseAndConfigScrolling(t *testing.T) {
	m := mkModel()
	m.width = 120
	m.height = 18
	m.repos = []domain.Repository{{Name: "repo", Path: "/r", Branch: "main"}}
	m.cursor = 0

	// 1. Stashes scrolling
	m.setDetailView(DetailStashes)
	m.activePanel = LogPanel
	m.stashes = make([]domain.StashInfo, 30)
	for i := range m.stashes {
		m.stashes[i] = domain.StashInfo{Index: i, Message: fmt.Sprintf("WIP stash #%02d", i)}
	}
	m.stashCursor = 24
	stashOut := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if !strings.Contains(stashOut, "WIP stash #24") {
		t.Fatalf("expected stash #24 visible after scroll:\n%s", stashOut)
	}
	if !strings.Contains(stashOut, "┃") {
		t.Fatalf("expected scrollbar in stashes panel:\n%s", stashOut)
	}

	// 2. Conflicts scrolling
	m.setDetailView(DetailConflicts)
	m.activePanel = ConflictPanel
	m.conflictFiles = make([]domain.ConflictFile, 30)
	for i := range m.conflictFiles {
		m.conflictFiles[i] = domain.ConflictFile{Name: fmt.Sprintf("pkg/file_%02d.go", i), Status: "both modified"}
	}
	m.conflictCursor = 27
	conflictOut := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if !strings.Contains(conflictOut, "pkg/file_27.go") {
		t.Fatalf("expected conflict file 27 visible after scroll:\n%s", conflictOut)
	}
	if !strings.Contains(conflictOut, "mergetool") {
		t.Fatalf("expected pinned conflict hint visible:\n%s", conflictOut)
	}

	// 3. Rebase scrolling
	m.setDetailView(DetailRebase)
	m.activePanel = RebasePanel
	m.rebaseItems = make([]domain.RebaseItem, 25)
	for i := range m.rebaseItems {
		m.rebaseItems[i] = domain.RebaseItem{
			Hash:    fmt.Sprintf("abc%04d", i),
			Action:  "pick",
			Message: fmt.Sprintf("commit message %02d", i),
		}
	}
	m.handleRebaseKeys(keyPress("G"))
	if m.rebaseCursor != 24 {
		t.Fatalf("expected rebaseCursor=24 after G, got %d", m.rebaseCursor)
	}
	rebaseOut := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if !strings.Contains(rebaseOut, "commit message 24") {
		t.Fatalf("expected commit 24 visible in rebase panel:\n%s", rebaseOut)
	}

	// 4. Config panel scrolling on short terminal
	m.setDetailView(DetailLog)
	m.activePanel = ConfigPanel
	m.height = 14
	m.configCursor = numConfigOptions - 1
	cfgOut := stripANSI(m.renderDetailPanel(m.rightPanelWidth(), m.panelHeight()))
	if !strings.Contains(cfgOut, "Relative Line Numbers") {
		t.Fatalf("expected last config option visible on short terminal:\n%s", cfgOut)
	}
}

func TestOverlayModalsScrollingAndMouseWheel(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 20

	// Tag filter modal scrolling
	m.availableTags = make([]string, 30)
	for i := range m.availableTags {
		m.availableTags[i] = fmt.Sprintf("tag-%02d", i)
	}
	m.pushOverlay(OverlayTagFilter)
	m.tagModalCursor = 25
	out := stripANSI(m.renderTagFilterModal(70, 14))
	if !strings.Contains(out, "tag-25") {
		t.Fatalf("expected tag-25 visible in tag filter modal:\n%s", out)
	}
	if !strings.Contains(out, "┃") {
		t.Fatalf("expected scrollbar in tag filter modal:\n%s", out)
	}

	// Mouse wheel moves cursor inside TagFilter overlay
	m.lastWheelTime = time.Time{}
	m.handleMouseWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.tagModalCursor != 26 {
		t.Fatalf("expected mouse wheel down to advance tagModalCursor to 26, got %d", m.tagModalCursor)
	}

	// Editor picker scrolling
	m.closeOverlay(OverlayTagFilter)
	m.availableEditors = make([]string, 25)
	for i := range m.availableEditors {
		m.availableEditors[i] = fmt.Sprintf("editor-%02d", i)
	}
	m.pushOverlay(OverlayEditorPicker)
	m.editorCursor = 22
	edOut := stripANSI(m.renderEditorModal())
	if !strings.Contains(edOut, "editor-22") {
		t.Fatalf("expected editor-22 visible in editor modal:\n%s", edOut)
	}
	if !strings.Contains(edOut, "┃") {
		t.Fatalf("expected scrollbar in editor modal:\n%s", edOut)
	}
}

func TestDetailLogMultiLineScrollAndJump(t *testing.T) {
	m := mkModel()
	m.width = 120
	m.height = 20
	m.handleResize(tea.WindowSizeMsg{Width: 120, Height: 20})
	m.activePanel = LogPanel
	m.detailView = DetailLog

	var lines []string
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("line %02d", i))
	}
	m.viewport.SetHeight(10)
	m.viewport.SetContent(strings.Join(lines, "\n"))

	m.handlePageDown(1)
	if m.viewport.YOffset() != 5 {
		t.Fatalf("expected DetailLog ctrl+d to scroll by 5 lines, got offset %d", m.viewport.YOffset())
	}

	m.handleJumpBottom()
	if m.viewport.YOffset() == 0 {
		t.Fatalf("expected DetailLog G to jump to bottom, got offset 0")
	}

	m.handleJumpTop()
	if m.viewport.YOffset() != 0 {
		t.Fatalf("expected DetailLog gg to jump to top, got offset %d", m.viewport.YOffset())
	}
}

func TestValidateBrowserURL(t *testing.T) {
	valid := []string{
		"https://github.com/user/repo",
		"http://gitlab.local/group/project",
	}
	for _, u := range valid {
		if err := validateBrowserURL(u); err != nil {
			t.Errorf("expected %q to be valid, got %v", u, err)
		}
	}

	invalid := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ssh://git@github.com/user/repo.git",
		"-a Calculator",
		"https://github.com/a\nb",
		"https:///missing-host",
	}
	for _, u := range invalid {
		if err := validateBrowserURL(u); err == nil {
			t.Errorf("expected %q to be rejected", u)
		}
	}
}

func TestRedactSensitiveTextExtended(t *testing.T) {
	cases := []struct {
		in       string
		mustHide string
	}{
		{"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig", "eyJhbGciOiJIUzI1NiJ9"},
		{"ssh://user:supersecret@git.example.com/repo.git", "supersecret"},
		{"token=ghp_1234567890abcdefghijklmnop", "ghp_1234567890"},
		{"github_pat_11AAAAAA_1234567890abcdefghij", "github_pat_11AAAAAA"},
		{"glpat-1234567890abcdefghij", "glpat-1234567890"},
		{"api_key=my_secret_key_value", "my_secret_key_value"},
	}
	for _, tc := range cases {
		got := redactSensitiveText(tc.in)
		if strings.Contains(got, tc.mustHide) {
			t.Errorf("redactSensitiveText(%q) leaked %q in %q", tc.in, tc.mustHide, got)
		}
	}
}
