package tui

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/domain"
	"github.com/joaooliveiratech/monogit/internal/pkg/config"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

var Version = "0.4.0"

const (
	splashMinDuration   = 650 * time.Millisecond
	maxTagsPerRepo      = 4
	maxTagLabelWidth    = 14
	searchSectionHeight = 4

	commitCharLimit     = 200
	commitInputWidth    = 50
	searchCharLimit     = 100
	searchInputWidth    = 30
	paletteCharLimit    = 80
	paletteInputWidth   = 40
	helpSearchCharLimit = 40
	helpSearchWidth     = 26

	maxCommandLogEntries = 120

	minLeftPanelRatio = 0.25
	maxLeftPanelRatio = 0.75

	minRightPanelWidth = 30
	minPanelWidth      = 24
	minContentHeight   = 5
	minBodyHeight      = 5
	footerOverhead     = 4

	fileListHeightPercent = 30
	minFileListHeight     = 5
	minDiffHeight         = 5
	diffFileHeaderGap     = 2

	minTerminalWidth   = 40
	minTerminalHeight  = 10
	compactLayoutWidth = 80

	resizeStep = 0.05

	// maxMotionCount caps a typed count so a stray "99999j" cannot stall the
	// event loop.
	maxMotionCount = 9999

	adjacentPrefetchDelay = 150 * time.Millisecond
	detailCacheTTL        = 5 * time.Second
	unpushedTagTTL        = 5 * time.Minute

	statusClearDuration = 3 * time.Second
	spinnerTickInterval = 80 * time.Millisecond
	splashTickInterval  = 90 * time.Millisecond

	// wheelDebounce throttles trackpads that emit wheel events far faster than
	// a list can usefully scroll.
	wheelDebounce = 45 * time.Millisecond
)

type repoDetailCacheEntry struct {
	modifiedCount  int
	untrackedCount int
	lastCommit     string
	log            string
	logGraph       bool
	updatedAt      time.Time
}

type unpushedTagCacheEntry struct {
	hasUnpushed bool
	lastChecked time.Time
}

type workspaceHealthStats struct {
	total     int
	clean     int
	dirty     int
	ahead     int
	behind    int
	conflicts int
	valid     bool
}

type Panel int

type RepoSortMode int

const (
	SortByName RepoSortMode = iota
	SortByStatus
	SortByActivity
)

func (s RepoSortMode) String() string {
	switch s {
	case SortByStatus:
		return "status"
	case SortByActivity:
		return "activity"
	default:
		return "name"
	}
}

const (
	RepoPanel Panel = iota
	LogPanel
	HelpPanel
	CommitWizardPanel
	DiffPanel
	CommandLogPanel
	ConflictPanel
	ConfigPanel
	RebasePanel
)

// DetailView is what the right-hand panel is showing. These are alternatives,
// not independent toggles, so a single value replaces the parallel booleans
// that previously had to be kept mutually exclusive by hand.
type DetailView int

const (
	DetailLog DetailView = iota
	DetailFiles
	DetailBranches
	DetailStashes
	DetailConflicts
	DetailRebase
	// DetailDiff takes over the whole frame: a file list beside the selected
	// file's diff, which is too cramped to read in half a terminal.
	DetailDiff
)

func (m *Model) showFiles() bool     { return m.detailView == DetailFiles }
func (m *Model) showBranches() bool  { return m.detailView == DetailBranches }
func (m *Model) showStashes() bool   { return m.detailView == DetailStashes }
func (m *Model) showConflicts() bool { return m.detailView == DetailConflicts }
func (m *Model) showRebase() bool    { return m.detailView == DetailRebase }
func (m *Model) showDiff() bool      { return m.detailView == DetailDiff }

// setDetailView switches the right-hand panel and clears the state belonging to
// the view being left behind.
func (m *Model) setDetailView(view DetailView) {
	if m.detailView == view {
		return
	}
	m.clearDetailState(m.detailView)
	m.detailView = view
}

// clearDetailState drops the state owned by one detail view.
func (m *Model) clearDetailState(view DetailView) {
	switch view {
	case DetailFiles:
		m.fileSelections = make(map[int]bool)
		m.currentDiff = ""
		m.compactDiff = false
		m.compactChanges = nil
		m.compactFetching = false
	case DetailStashes:
		m.stashFiles = nil
		m.stashFileCursor = 0
		m.stashFileScroll = 0
		m.stashFilesFocus = false
		m.stashScroll = 0
	case DetailBranches:
		m.branchScroll = 0
	case DetailConflicts:
		m.conflictFiles = nil
		m.conflictCursor = 0
		m.conflictScroll = 0
	case DetailRebase:
		m.rebaseItems = nil
		m.rebaseCursor = 0
		m.rebaseScroll = 0
		m.rebaseFetching = false
	case DetailDiff:
		m.currentDiff = ""
		m.parsedDiff = parsedDiff{}
		m.diffCommitHash = ""
		m.diffRenderedRaw = ""
		m.diffRenderedLines = nil
		m.compactDiff = false
		m.compactChanges = nil
	}
}

// resetDetailState clears every detail view's state, whichever one is active.
func (m *Model) resetDetailState() {
	for _, view := range []DetailView{DetailFiles, DetailBranches, DetailStashes, DetailConflicts, DetailRebase, DetailDiff} {
		m.clearDetailState(view)
	}
	m.detailView = DetailLog
}

// Overlay is a layer drawn on top of the dashboard that owns the keyboard while
// it is open. Overlays stack: opening one suspends the layer beneath it and
// closing one hands control back, so Esc unwinds them one at a time.
type Overlay int

const (
	OverlayConfirm Overlay = iota
	OverlayHelp
	OverlayEditorPicker
	OverlaySearch
	OverlayStatusFilter
	OverlayTagFilter
	OverlayTagAssign
	OverlayInput
	OverlayPalette
)

// replacesFrame reports whether an overlay is drawn as its own full frame.
// Search and tag assignment render inside the dashboard instead, so they leave
// the body visible beneath them.
func (o Overlay) replacesFrame() bool {
	switch o {
	case OverlaySearch, OverlayTagAssign:
		return false
	}
	return true
}

func (m *Model) pushOverlay(o Overlay) {
	if m.hasOverlay(o) {
		return
	}
	m.overlays = append(m.overlays, o)
}

// closeOverlay removes an overlay wherever it sits in the stack, so a layer can
// dismiss itself without disturbing the ones around it.
func (m *Model) closeOverlay(o Overlay) {
	for i, current := range m.overlays {
		if current == o {
			m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
			return
		}
	}
}

func (m *Model) popOverlay() {
	if len(m.overlays) > 0 {
		m.overlays = m.overlays[:len(m.overlays)-1]
	}
}

func (m *Model) clearOverlays() {
	m.overlays = m.overlays[:0]
}

func (m *Model) hasOverlay(o Overlay) bool {
	return slices.Contains(m.overlays, o)
}

// topOverlay reports the overlay currently holding the keyboard.
func (m *Model) topOverlay() (Overlay, bool) {
	if len(m.overlays) == 0 {
		return 0, false
	}
	return m.overlays[len(m.overlays)-1], true
}

func (m *Model) showConfirmModal() bool { return m.hasOverlay(OverlayConfirm) }
func (m *Model) showHelp() bool         { return m.hasOverlay(OverlayHelp) }
func (m *Model) showEditorModal() bool  { return m.hasOverlay(OverlayEditorPicker) }
func (m *Model) searchMode() bool       { return m.hasOverlay(OverlaySearch) }
func (m *Model) filterModal() bool      { return m.hasOverlay(OverlayStatusFilter) }
func (m *Model) tagFilterModal() bool   { return m.hasOverlay(OverlayTagFilter) }
func (m *Model) tagAssignModal() bool   { return m.hasOverlay(OverlayTagAssign) }
func (m *Model) inputMode() bool        { return m.hasOverlay(OverlayInput) }
func (m *Model) paletteOpen() bool      { return m.hasOverlay(OverlayPalette) }

type StatusFilterType int

const (
	FilterAll StatusFilterType = iota
	FilterDirty
	FilterBehind
	FilterAhead
	FilterConflicts
	FilterTagged
)

type CommitStep int

const (
	StepAddOption CommitStep = iota
	StepSelectFiles
	StepMessage
)

type CommitMode int

const (
	CommitModeAll CommitMode = iota
	CommitModeSelected
)

type CommandLogEntry struct {
	Time     time.Time
	RepoName string
	Command  string
	Output   string
	Error    error
}

type Model struct {
	gitUC     domain.RepositoryOperator
	cancelCtx context.Context
	cancel    context.CancelFunc
	cfg       config.Config

	activePanel     Panel
	previousPanel   Panel
	quitting        bool
	showSplash      bool
	splashStartedAt time.Time
	splashReady     bool
	splashFrame     int
	viewGraph       bool
	statusMsg       string
	statusMsgID     int
	inputAction     string

	repos               []domain.Repository
	rootPath            string
	fetchInterval       time.Duration
	fetchTickerStarted  bool
	logAutoScrollBottom bool
	sortMode             RepoSortMode
	pendingEditorTarget  string
	pendingHunkPatch     string
	diffIgnoreWhitespace bool
	diffSearchQuery      string
	diffCommitHash       string
	diffRenderedRaw      string
	diffRenderedLines    []string
	lastFocusRefresh     time.Time
	bulkProgress         *atomic.Int64
	bulkTotal            int
	bulkOpLabel          string
	cursor               int
	fetchingAll          bool

	tagFilter          []string
	tagFilterActive    bool
	tagModalCursor     int
	tagModalScroll     int
	tagModalSelections map[int]bool
	availableTags      []string
	tagEditorRepo      string

	statusFilter      StatusFilterType
	filterModalCursor int

	searchQuery string

	cachedModifiedCount  int
	cachedUntrackedCount int
	cachedLastCommit     string
	cachedLog            string
	cachedDetailFor      string
	cachedLogFor         string
	cachedLogGraph       bool
	detailCache          map[string]repoDetailCacheEntry

	files           []domain.FileStatus
	fileCursor      int
	fileSelections  map[int]bool
	branches        []domain.BranchInfo
	branchCursor    int
	branchScroll    int
	stashes         []domain.StashInfo
	stashCursor     int
	stashScroll     int
	stashFiles      []string
	stashFileCursor int
	stashFileScroll int
	stashFilesFocus bool
	detailView      DetailView

	width        int
	height       int
	viewport     viewport.Model
	repoViewport viewport.Model
	fileViewport viewport.Model
	diffViewport  viewport.Model
	spinnerFrame  int
	spinnerActive bool

	commitStep         CommitStep
	commitMode         CommitMode
	commitWizardCursor int
	commitInput        textinput.Model
	searchInput        textinput.Model
	helpSearchInput    textinput.Model
	confirmModalTitle  string
	confirmModalDetail string
	confirmModalAction string

	pendingCommitMessage string
	pendingCommitFiles   []string
	pendingBranchName    string
	pendingTagVersion    string
	pendingTagMessage    string
	pendingPattern       string
	pendingTagName       string
	pendingCommitHash    string

	availableEditors []string
	editorCursor     int
	editorScroll     int
	configCursor     int
	configScroll     int

	currentDiff      string
	parsedDiff       parsedDiff
	diffFetching     bool
	splitDiff        bool
	diffWrap         bool
	diffHideFiles    bool
	diffHScroll      int
	diffHunkRows     []int
	diffContentStale bool
	detailLoading    bool
	scanning         bool

	conflictFiles   []domain.ConflictFile
	conflictCursor  int
	conflictScroll  int
	compactDiff     bool
	compactChanges  []domain.CompactChange
	compactFetching bool

	rebaseItems    []domain.RebaseItem
	rebaseCursor   int
	rebaseScroll   int
	rebaseFetching bool

	commandLogs        []CommandLogEntry
	commandLogLineOffs []int
	logViewport        viewport.Model
	helpViewport       viewport.Model
	commandLogCursor   int

	selectionActive bool
	selectionPanel  Panel
	selectionStart  int
	selectionEnd    int

	leftPanelRatio   float64
	rerenderDebounce time.Time
	lastWheelTime    time.Time
	concurrency      int

	unpushedTagCache map[string]unpushedTagCacheEntry

	// paletteInput and paletteCursor drive the ":" command palette.
	paletteInput  textinput.Model
	paletteCursor int
	paletteScroll int

	// pending is the motion currently being typed, such as the "3g" of "3gg".
	pending pendingInput

	// jumpList records visited repositories so ctrl+o and ctrl+i can retrace
	// the path the cursor took. jumpIndex is the position within it.
	jumpList  []string
	jumpIndex int

	// lastAction is the most recent repeatable action, replayed by ".".
	lastAction repeatableAction

	// overlays is the stack of layers drawn over the dashboard, innermost last.
	overlays []Overlay

	// viewportsDirty defers panel re-rendering to the next View.
	viewportsDirty bool

	// repoIndexCache maps repository paths to their index in m.repos.
	repoIndexCache map[string]int

	// filteredReposCache avoids re-filtering m.repos on every keypress.
	filteredReposCache       []domain.Repository
	filteredReposValid       bool
	filteredReposSearchQuery string

	healthCache workspaceHealthStats
}

// newTextInput builds a prompt sharing the MonoGit input styling. Bubble Tea v2
// sets width and styles through methods rather than fields.
func newTextInput(placeholder, prompt string, charLimit, width int) textinput.Model {
	input := textinput.New()
	input.Placeholder = placeholder
	if prompt != "" {
		input.Prompt = prompt
	}
	input.CharLimit = charLimit
	input.SetWidth(width)

	state := textinput.StyleState{
		Prompt: ui.LabelStyle,
		Text:   ui.ValueStyle,
	}
	styles := input.Styles()
	styles.Focused = state
	styles.Blurred = state
	input.SetStyles(styles)

	return input
}

func NewModel(rootPath string, fetchInterval time.Duration, gitUC domain.RepositoryOperator) Model {
	return NewModelWithConfig(rootPath, fetchInterval, gitUC, config.LoadConfig())
}

func NewModelWithConfig(rootPath string, fetchInterval time.Duration, gitUC domain.RepositoryOperator, cfg config.Config) Model {
	ti := newTextInput("Commit message...", "", commitCharLimit, commitInputWidth)
	si := newTextInput("Filter repos...", "", searchCharLimit, searchInputWidth)
	pi := newTextInput("command", ":", paletteCharLimit, paletteInputWidth)
	hi := newTextInput("Type to filter shortcuts...", "🔍 ", helpSearchCharLimit, helpSearchWidth)

	ui.ApplyTheme(cfg.Theme)
	ctx, cancel := context.WithCancel(context.Background())

	model := Model{
		gitUC:              gitUC,
		cancelCtx:          ctx,
		cancel:             cancel,
		cfg:                cfg,
		rootPath:           rootPath,
		fetchInterval:      fetchInterval,
		commitInput:        ti,
		searchInput:        si,
		helpSearchInput:    hi,
		paletteInput:       pi,
		spinnerFrame:       0,
		spinnerActive:      true,
		showSplash:         true,
		splashStartedAt:    time.Now(),
		viewGraph:          true,
		diffWrap:           true,
		fileSelections:     make(map[int]bool),
		tagModalSelections: make(map[int]bool),
		scanning:           true,
		repoViewport:       viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		viewport:           viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		fileViewport:       viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		diffViewport:       viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		logViewport:        viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		helpViewport:       viewport.New(viewport.WithWidth(0), viewport.WithHeight(0)),
		leftPanelRatio:     cfg.LeftPanelRatio,
		detailCache:        make(map[string]repoDetailCacheEntry),
		concurrency:        cfg.Concurrency,
		unpushedTagCache:   make(map[string]unpushedTagCacheEntry),
		bulkProgress:       &atomic.Int64{},
	}

	model.refreshAvailableTags()
	return model
}

func (m *Model) Init() tea.Cmd {
	m.spinnerActive = true
	return tea.Batch(
		m.loadStartupReposCmd(m.rootPath),
		m.scanReposCmd(m.rootPath),
		spinnerTickCmd(),
		splashTickCmd(),
	)
}

func (m *Model) hasActiveFilter() bool {
	return m.statusFilter != FilterAll || (m.tagFilterActive && len(m.tagFilter) > 0) || m.searchFilterQuery() != ""
}

func (m *Model) isRepoStale(repoPath string) bool {
	if repoPath == "" {
		return false
	}
	r := m.selectedRepo()
	return r == nil || r.Path != repoPath
}

func (m *Model) findRepoIndexByPath(path string) int {
	if idx, ok := m.repoIndexByPath()[path]; ok {
		return idx
	}
	return -1
}

func (m *Model) selectedRepo() *domain.Repository {
	if len(m.repos) == 0 || m.cursor < 0 || m.cursor >= len(m.repos) {
		return nil
	}
	if m.hasActiveFilter() && len(m.filteredRepos()) == 0 {
		return nil
	}
	return &m.repos[m.cursor]
}

func (m Model) leftPanelWidth() int {
	if m.isCompactLayout() {
		return m.width
	}
	w := int(float64(m.width) * m.leftPanelRatio)
	if w < minPanelWidth {
		w = minPanelWidth
	}
	if w > m.width-minRightPanelWidth && m.width > minPanelWidth+minRightPanelWidth {
		w = m.width - minRightPanelWidth
	}
	return w
}

func (m Model) rightPanelWidth() int {
	if m.isCompactLayout() {
		return m.width
	}
	return m.width - m.leftPanelWidth()
}

func (m Model) isCompactLayout() bool {
	return m.width > 0 && m.width < compactLayoutWidth
}

func (m Model) usesSideBySideDiff() bool {
	return !m.isCompactLayout() && m.rightPanelWidth() >= 72
}

func (m Model) panelHeight() int {
	h := m.height - footerOverhead
	if h < minContentHeight {
		h = minContentHeight
	}
	return h
}

func (m Model) selectedFiles() []string {
	selected := make([]string, 0, len(m.files))
	for i, f := range m.files {
		if m.fileSelections[i] {
			selected = append(selected, f.Name)
		}
	}
	return selected
}

func (m *Model) startBulkProgress(label string, total int) {
	if m.bulkProgress == nil {
		m.bulkProgress = &atomic.Int64{}
	}
	m.bulkProgress.Store(0)
	m.bulkTotal = total
	m.bulkOpLabel = label
}

func (m *Model) clearBulkProgress() {
	if m.bulkProgress != nil {
		m.bulkProgress.Store(0)
	}
	m.bulkTotal = 0
	m.bulkOpLabel = ""
}

func (m Model) isBusy() bool {
	if m.diffFetching || m.scanning || m.detailLoading || m.rebaseFetching || m.compactFetching || m.fetchingAll {
		return true
	}
	for _, r := range m.repos {
		if r.Fetching || r.Pulling || r.Pushing || r.Stashing || r.Committing || r.CheckingOut || r.Merging || r.Tagging {
			return true
		}
	}
	return false
}

func (m *Model) cancelSpecialModes() {
	m.resetDetailState()
	m.clearOverlays()
	m.confirmModalTitle = ""
	m.confirmModalDetail = ""
	m.confirmModalAction = ""
	m.commitStep = StepAddOption
	m.commitMode = CommitModeAll
	m.commitWizardCursor = 0
	m.statusMsg = ""
	m.pendingCommitMessage = ""
	m.pendingCommitFiles = nil
	m.pendingBranchName = ""
	m.pendingTagVersion = ""
	m.pendingTagMessage = ""
	m.pendingPattern = ""
	m.pendingTagName = ""
	m.pendingCommitHash = ""
	m.configCursor = 0
	m.clearSelection()
	m.filterModalCursor = 0
	m.tagEditorRepo = ""
}

// invalidateFilterCache clears the filteredRepos cache. Call this whenever
// m.repos, m.tagFilter, m.tagFilterActive, m.statusFilter, m.sortMode, or m.searchQuery changes.
func (m *Model) invalidateFilterCache() {
	m.filteredReposCache = nil
	m.filteredReposValid = false
	m.filteredReposSearchQuery = ""
	m.repoIndexCache = nil
	m.healthCache.valid = false
}

func (m *Model) filteredRepos() []domain.Repository {
	query := m.searchFilterQuery()
	if m.filteredReposValid && m.filteredReposSearchQuery == query {
		return m.filteredReposCache
	}

	repos := m.repos

	if m.statusFilter != FilterAll {
		var filtered []domain.Repository
		for _, r := range repos {
			switch m.statusFilter {
			case FilterDirty:
				if r.IsDirty {
					filtered = append(filtered, r)
				}
			case FilterBehind:
				if r.Behind > 0 {
					filtered = append(filtered, r)
				}
			case FilterAhead:
				if r.Ahead > 0 {
					filtered = append(filtered, r)
				}
			case FilterConflicts:
				if r.HasConflicts {
					filtered = append(filtered, r)
				}
			case FilterTagged:
				if len(r.Tags) > 0 {
					filtered = append(filtered, r)
				}
			}
		}
		repos = filtered
	}

	if m.tagFilterActive && len(m.tagFilter) > 0 {
		tagSet := make(map[string]bool)
		for _, t := range m.tagFilter {
			tagSet[t] = true
		}
		var filtered []domain.Repository
		for _, r := range repos {
			for _, t := range r.Tags {
				if tagSet[t] {
					filtered = append(filtered, r)
					break
				}
			}
		}
		repos = filtered
	}

	if query != "" {
		var filtered []domain.Repository
		for _, r := range repos {
			if fuzzyMatch(query, r.Name) {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}

	if m.sortMode != SortByName && len(repos) > 1 {
		sorted := slices.Clone(repos)
		switch m.sortMode {
		case SortByStatus:
			slices.SortFunc(sorted, func(a, b domain.Repository) int {
				sa, sb := repoUrgencyRank(a), repoUrgencyRank(b)
				if sa != sb {
					return sa - sb
				}
				return strings.Compare(a.Name, b.Name)
			})
		case SortByActivity:
			slices.SortFunc(sorted, func(a, b domain.Repository) int {
				if !a.LastFetch.Equal(b.LastFetch) {
					if a.LastFetch.After(b.LastFetch) {
						return -1
					}
					return 1
				}
				return strings.Compare(a.Name, b.Name)
			})
		}
		repos = sorted
	}

	m.filteredReposCache = repos
	m.filteredReposValid = true
	m.filteredReposSearchQuery = query
	return repos
}

func repoUrgencyRank(r domain.Repository) int {
	switch {
	case r.HasConflicts:
		return 0
	case r.IsDirty:
		return 1
	case r.Behind > 0:
		return 2
	case r.Ahead > 0:
		return 3
	default:
		return 4
	}
}

// filteredPathSet indexes the repositories currently visible under the active
// filters, so bulk actions can tell in O(1) whether a repository is in scope.
func (m *Model) filteredPathSet() map[string]bool {
	filtered := m.filteredRepos()
	paths := make(map[string]bool, len(filtered))
	for _, r := range filtered {
		paths[r.Path] = true
	}
	return paths
}

func (m *Model) searchFilterQuery() string {
	if m.searchMode() {
		return strings.TrimSpace(m.searchInput.Value())
	}
	return m.searchQuery
}

func fuzzyMatch(query, name string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	name = strings.ToLower(name)
	if query == "" {
		return true
	}
	for _, token := range strings.Fields(query) {
		if !strings.Contains(name, token) {
			return false
		}
	}
	return true
}

func (m *Model) refreshAvailableTags() {
	tagMap := make(map[string]bool)
	for _, repo := range m.repos {
		for _, t := range repo.Tags {
			tagMap[t] = true
		}
	}
	m.availableTags = make([]string, 0, len(tagMap))
	for t := range tagMap {
		m.availableTags = append(m.availableTags, t)
	}
	slices.Sort(m.availableTags)
}

func (m *Model) repoTagCount(repoPath string) int {
	tags := m.cfg.RepoTags[repoPath]
	return len(tags)
}

func (m *Model) repoHasTag(repoPath, tag string) bool {
	for _, current := range m.cfg.RepoTags[repoPath] {
		if current == tag {
			return true
		}
	}
	return false
}

func (m *Model) syncCursorToFilter() {
	filtered := m.filteredRepos()
	if len(filtered) == 0 {
		return
	}
	if m.cursor < 0 || m.cursor >= len(m.repos) {
		for i := range m.repos {
			if m.repos[i].Path == filtered[0].Path {
				m.cursor = i
				return
			}
		}
		return
	}
	current := m.repos[m.cursor]
	for _, r := range filtered {
		if r.Path == current.Path {
			return
		}
	}
	for i := range m.repos {
		if m.repos[i].Path == filtered[0].Path {
			m.cursor = i
			return
		}
	}
}

func (m *Model) clearCommandLogs() {
	m.commandLogs = nil
	m.commandLogCursor = 0
	m.logAutoScrollBottom = false
	m.refreshViewports()
}

func (m *Model) clearCachedRepoDetailState() {
	m.cachedModifiedCount = 0
	m.cachedUntrackedCount = 0
	m.cachedLastCommit = ""
	m.cachedLog = ""
	m.cachedDetailFor = ""
	m.cachedLogFor = ""
	m.cachedLogGraph = false
}

func (m *Model) invalidateRepoDetail(path string) {
	delete(m.detailCache, path)
	if m.cachedDetailFor == path {
		m.clearCachedRepoDetailState()
	}
}

func (m *Model) restoreFreshRepoDetail(path string) bool {
	entry, ok := m.detailCache[path]
	if !ok || time.Since(entry.updatedAt) >= detailCacheTTL {
		return false
	}
	m.cachedModifiedCount = entry.modifiedCount
	m.cachedUntrackedCount = entry.untrackedCount
	m.cachedLastCommit = entry.lastCommit
	m.cachedLog = entry.log
	m.cachedDetailFor = path
	m.cachedLogFor = path
	m.cachedLogGraph = entry.logGraph
	m.detailLoading = false
	return true
}

func (m *Model) appendCommandLog(entry CommandLogEntry) {
	entry.Output = redactSensitiveText(entry.Output)
	if entry.Error != nil {
		entry.Error = errors.New(redactSensitiveText(entry.Error.Error()))
	}
	m.commandLogs = append(m.commandLogs, entry)
	if len(m.commandLogs) > maxCommandLogEntries {
		m.commandLogs = append([]CommandLogEntry(nil), m.commandLogs[len(m.commandLogs)-maxCommandLogEntries:]...)
	}
	m.logAutoScrollBottom = true
	m.refreshViewports()
}

var (
	credentialURLPattern = regexp.MustCompile(`(?i)((?:https?|ssh|git)://)[^/@\s]+@`)
	secretValuePattern   = regexp.MustCompile(`(?i)(access_token|api_key|apikey|token|password|passwd|secret|authorization)(=|:)\S+`)
	authHeaderPattern    = regexp.MustCompile(`(?i)(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
	patTokenPattern      = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,})\b`)
)

func redactSensitiveText(value string) string {
	value = credentialURLPattern.ReplaceAllString(value, `${1}***@`)
	value = authHeaderPattern.ReplaceAllString(value, `${1} [REDACTED]`)
	value = patTokenPattern.ReplaceAllString(value, `[REDACTED_TOKEN]`)
	return secretValuePattern.ReplaceAllString(value, `${1}${2}[REDACTED]`)
}

func (m *Model) clearSelection() {
	m.selectionActive = false
	m.selectionPanel = RepoPanel
	m.selectionStart = 0
	m.selectionEnd = 0
}

func (m *Model) beginSelection(panel Panel, index int) {
	m.selectionActive = true
	m.selectionPanel = panel
	m.selectionStart = index
	m.selectionEnd = index
}

func (m *Model) updateSelection(panel Panel, index int) {
	if !m.selectionActive || m.selectionPanel != panel {
		return
	}
	m.selectionEnd = index
}

func (m *Model) selectionBounds() (Panel, int, int, bool) {
	if !m.selectionActive {
		return RepoPanel, 0, 0, false
	}
	start := m.selectionStart
	end := m.selectionEnd
	if start > end {
		start, end = end, start
	}
	return m.selectionPanel, start, end, true
}

func (m *Model) lineSelected(panel Panel, index int) bool {
	selPanel, start, end, ok := m.selectionBounds()
	if !ok || selPanel != panel {
		return false
	}
	return index >= start && index <= end
}

func (m *Model) GetVisiblePanels() []Panel {
	panels := []Panel{RepoPanel}

	switch {
	case m.activePanel == CommandLogPanel:
		panels = append(panels, CommandLogPanel)
	case m.activePanel == ConfigPanel:
		panels = append(panels, ConfigPanel)
	default:
		switch m.detailView {
		case DetailFiles:
			panels = append(panels, LogPanel, DiffPanel)
		case DetailStashes:
			if m.stashFilesFocus {
				panels = append(panels, LogPanel, DiffPanel)
			} else {
				panels = append(panels, LogPanel)
			}
		case DetailConflicts:
			panels = append(panels, ConflictPanel)
		default:
			panels = append(panels, LogPanel)
		}
	}

	return panels
}

var spinnerFrames = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

func (m *Model) spinnerView() string {
	return spinnerFrames[m.spinnerFrame%len(spinnerFrames)]
}

var _ tea.Model = &Model{}

func (m *Model) isStatusPersistent() bool {
	if m.statusMsg == "Auto-fetching..." || m.statusMsg == "Enter commit message..." || m.scanning || m.quitting {
		return true
	}
	return false
}
