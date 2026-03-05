package ui

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/houshuang/claude-tool/internal/claude"
	"github.com/houshuang/claude-tool/internal/config"
	"github.com/houshuang/claude-tool/internal/git"
	"github.com/houshuang/claude-tool/internal/github"
	"github.com/houshuang/claude-tool/internal/process"
	"github.com/houshuang/claude-tool/internal/slot"
	"github.com/houshuang/claude-tool/internal/terminal"
)

// ViewMode represents the current view mode
type ViewMode int

const (
	ViewModeSlots ViewMode = iota
	ViewModePRList
	ViewModeWindows
	ViewModeHelp
)

// Model is the main application state
type Model struct {
	// Slot management
	slots    *slot.Manager
	selected int

	// Services
	gitSvc     *git.Service
	claudeSvc  *claude.Service
	githubSvc  *github.Service
	processMgr *process.Manager
	iterm      *terminal.ITerm

	// UI state
	viewMode     ViewMode
	prList       []github.PRInfo
	prSelected   int
	prFeed       *github.PRFeed
	prFeedIdx    int  // Index in flattened PR list
	focusRight   bool // True if focus is on PR column
	allSessions  []terminal.SessionInfo
	sessSelected int
	statusMsg    string
	errorMsg     string
	width        int
	height       int
	lastRefresh  time.Time

	// Refresh configuration
	refreshing      bool
	refreshInterval time.Duration

	// App config
	cfg *config.Config

	// Claude usage cache
	usageCache *claude.UsageCache
}

// RefreshMsg is sent when data should be refreshed
type RefreshMsg struct{}

// RefreshDoneMsg is sent when refresh is complete
type RefreshDoneMsg struct {
	err error
}

// PRListMsg is sent when PR list is fetched
type PRListMsg struct {
	prs []github.PRInfo
	err error
}

// WindowsMsg is sent when windows list is fetched
type WindowsMsg struct {
	sessions []terminal.SessionInfo
	err      error
}

// PRFeedMsg is sent when PR feed is fetched
type PRFeedMsg struct {
	feed *github.PRFeed
	err  error
}

// TickMsg is sent periodically for auto-refresh
type TickMsg time.Time

// UsageTickMsg is sent periodically to refresh usage data
type UsageTickMsg time.Time

// UsageMsg is sent when usage data is fetched
type UsageMsg struct {
	usage *claude.Usage
	err   error
}

// NewModelFromConfig creates a new application model from a config
func NewModelFromConfig(cfg *config.Config) Model {
	slotPaths := cfg.GetSlotPaths()
	var mgr *slot.Manager
	if len(slotPaths) > 0 {
		mgr = slot.NewManagerFromConfig(slotPaths)
	} else {
		mgr = slot.DetectSlots(cfg.BasePath)
	}

	refreshInterval := time.Duration(cfg.RefreshInterval) * time.Second
	if refreshInterval <= 0 {
		refreshInterval = 5 * time.Second
	}

	return Model{
		slots:           mgr,
		selected:        0,
		gitSvc:          git.NewService(),
		claudeSvc:       claude.NewService(),
		githubSvc:       github.NewService(),
		processMgr:      process.NewManager(&cfg.Server, cfg.BasePath),
		iterm:           terminal.NewITerm(),
		viewMode:        ViewModeSlots,
		prList:          nil,
		prSelected:      0,
		lastRefresh:     time.Now(),
		refreshInterval: refreshInterval,
		cfg:             cfg,
		usageCache:      claude.NewUsageCache(5 * time.Minute),
	}
}

// Init initializes the model
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.refreshAllSlots(),
		m.fetchPRFeed(),
		m.fetchUsage(),
		m.tickCmd(),
		m.usageTickCmd(),
	)
}

// fetchUsage fetches Claude usage data in background
func (m Model) fetchUsage() tea.Cmd {
	return func() tea.Msg {
		usage, err := claude.CaptureUsage()
		return UsageMsg{usage: usage, err: err}
	}
}

// tickCmd creates a tick command for auto-refresh
func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(m.refreshInterval, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// usageTickCmd creates a tick command for usage refresh (every 5 min)
func (m Model) usageTickCmd() tea.Cmd {
	return tea.Tick(5*time.Minute, func(t time.Time) tea.Msg {
		return UsageTickMsg(t)
	})
}

// refreshAllSlots refreshes data for all slots
func (m Model) refreshAllSlots() tea.Cmd {
	return func() tea.Msg {
		// Detect running server instances
		m.processMgr.DetectRunningServers(m.slots.Slots)

		for _, s := range m.slots.Slots {
			// Update git status
			m.gitSvc.UpdateSlotGitStatus(s)

			// Update Claude state
			m.claudeSvc.UpdateSlotClaudeState(s)

			// Update Claude sessions
			m.claudeSvc.UpdateSlotClaudeSessions(s)

			// Update PR status (only if on a feature branch)
			if s.Git.Branch != "main" && s.Git.Branch != "master" {
				m.githubSvc.UpdateSlotPRStatus(s)
			}

			// Update terminal sessions
			sessions, err := m.iterm.GetSessionsForPath(s.Name)
			if err == nil {
				s.Sessions = nil
				for _, sess := range sessions {
					s.Sessions = append(s.Sessions, slot.TerminalSession{
						Name: sess.Name,
						Tab:  sess.Tab,
					})
				}
			}
		}
		return RefreshDoneMsg{}
	}
}

// fetchPRList fetches the list of open PRs
func (m Model) fetchPRList() tea.Cmd {
	return func() tea.Msg {
		// Use first slot's directory for gh CLI
		if len(m.slots.Slots) == 0 {
			return PRListMsg{err: nil}
		}
		prs, err := m.githubSvc.ListMyPRs(m.slots.Slots[0].Path)
		return PRListMsg{prs: prs, err: err}
	}
}

// fetchAllWindows fetches all open iTerm sessions
func (m Model) fetchAllWindows() tea.Cmd {
	return func() tea.Msg {
		sessions, err := m.iterm.GetAllSessions()
		return WindowsMsg{sessions: sessions, err: err}
	}
}

// fetchPRFeed fetches the PR feed
func (m Model) fetchPRFeed() tea.Cmd {
	return func() tea.Msg {
		if len(m.slots.Slots) == 0 {
			return PRFeedMsg{err: nil}
		}
		feed, err := m.githubSvc.GetPRFeed(m.slots.Slots[0].Path)
		return PRFeedMsg{feed: feed, err: err}
	}
}

// SelectedSlot returns the currently selected slot
func (m Model) SelectedSlot() *slot.Slot {
	return m.slots.GetSlotByIndex(m.selected)
}

// getPRFeedCount returns the total number of PRs in the feed
func (m Model) getPRFeedCount() int {
	if m.prFeed == nil {
		return 0
	}
	return len(m.prFeed.MyOpen) + len(m.prFeed.Recent) + len(m.prFeed.Merged)
}

// getSelectedPR returns the currently selected PR from the feed
func (m Model) getSelectedPR() *github.PRInfo {
	if m.prFeed == nil {
		return nil
	}

	idx := m.prFeedIdx

	// My Open PRs
	if idx < len(m.prFeed.MyOpen) {
		return &m.prFeed.MyOpen[idx]
	}
	idx -= len(m.prFeed.MyOpen)

	// Recent PRs
	if idx < len(m.prFeed.Recent) {
		return &m.prFeed.Recent[idx]
	}
	idx -= len(m.prFeed.Recent)

	// Merged PRs
	if idx < len(m.prFeed.Merged) {
		return &m.prFeed.Merged[idx]
	}

	return nil
}

// Update handles messages and updates state
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case TickMsg:
		// Auto-refresh
		return m, tea.Batch(
			m.refreshAllSlots(),
			m.tickCmd(),
		)

	case RefreshDoneMsg:
		m.refreshing = false
		m.lastRefresh = time.Now()
		if msg.err != nil {
			m.errorMsg = msg.err.Error()
		}
		return m, nil

	case PRListMsg:
		m.prList = msg.prs
		if msg.err != nil {
			m.errorMsg = msg.err.Error()
		}
		return m, nil

	case WindowsMsg:
		m.allSessions = msg.sessions
		if msg.err != nil {
			m.errorMsg = msg.err.Error()
		}
		return m, nil

	case PRFeedMsg:
		m.prFeed = msg.feed
		if msg.err != nil {
			m.errorMsg = msg.err.Error()
		}
		return m, nil

	case UsageMsg:
		if msg.err == nil && msg.usage != nil {
			// Update the cache with new usage data
			m.usageCache = claude.NewUsageCacheWithData(msg.usage)
		}
		return m, nil

	case UsageTickMsg:
		// Refresh usage data every 5 minutes
		return m, tea.Batch(
			m.fetchUsage(),
			m.usageTickCmd(),
		)
	}

	return m, nil
}

// handleKeyPress handles keyboard input
func (m Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Clear status messages on any key press
	m.statusMsg = ""
	m.errorMsg = ""

	switch m.viewMode {
	case ViewModeSlots:
		return m.handleSlotsKeys(msg)
	case ViewModePRList:
		return m.handlePRListKeys(msg)
	case ViewModeWindows:
		return m.handleWindowsKeys(msg)
	case ViewModeHelp:
		return m.handleHelpKeys(msg)
	}

	return m, nil
}

// handleSlotsKeys handles keyboard input in slots view
func (m Model) handleSlotsKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab", "left", "right":
		// Toggle focus between columns
		m.focusRight = !m.focusRight
		return m, nil

	case "up", "k":
		if m.focusRight {
			// Navigate PR list
			if m.prFeedIdx > 0 {
				m.prFeedIdx--
			}
		} else {
			if m.selected > 0 {
				m.selected--
			}
		}

	case "down", "j":
		if m.focusRight {
			// Navigate PR list
			prCount := m.getPRFeedCount()
			if m.prFeedIdx < prCount-1 {
				m.prFeedIdx++
			}
		} else {
			if m.selected < len(m.slots.Slots)-1 {
				m.selected++
			}
		}

	case "enter":
		if m.focusRight {
			// Open selected PR in browser
			pr := m.getSelectedPR()
			if pr != nil {
				s := m.SelectedSlot()
				if s != nil {
					m.githubSvc.OpenPRInBrowser(s.Path, pr.Number)
					m.statusMsg = fmt.Sprintf("Opened PR #%d in browser", pr.Number)
				}
			}
		} else {
			// Open plain terminal in iTerm for selected slot
			s := m.SelectedSlot()
			if s != nil {
				if err := m.iterm.OpenTerminal(s.Name, s.Path); err != nil {
					m.errorMsg = err.Error()
				} else {
					m.statusMsg = "Opened terminal for " + s.Name
				}
			}
		}

	case "C":
		// Focus existing or open Claude in iTerm for selected slot
		s := m.SelectedSlot()
		if s != nil {
			focused, err := m.iterm.FocusOrOpenClaude(s.Name, s.Path, s.Git.Branch)
			if err != nil {
				m.errorMsg = err.Error()
			} else if focused {
				m.statusMsg = "Focused Claude for " + s.Name
			} else {
				m.statusMsg = "Opened Claude for " + s.Name
			}
		}

	case "l":
		// Launch dev server
		s := m.SelectedSlot()
		if s != nil {
			_, err := m.processMgr.LaunchServer(s)
			if err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Launched server for " + s.Name
			}
		}

	case "L":
		// View server logs in new tab
		s := m.SelectedSlot()
		if s != nil {
			logPath := m.processMgr.GetLogPath(s.Name)
			if err := m.iterm.OpenServerTab(s.Name, s.Path, logPath); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Opened logs for " + s.Name
			}
		}

	case "s":
		// Stop dev server
		s := m.SelectedSlot()
		if s != nil {
			if err := m.processMgr.StopServer(s.Name); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Stopped server for " + s.Name
				s.Process = nil
			}
		}

	case "p":
		// Open PR in browser
		s := m.SelectedSlot()
		if s != nil && s.PR.HasPR {
			if err := m.githubSvc.OpenPRInBrowser(s.Path, s.PR.Number); err != nil {
				m.errorMsg = err.Error()
			}
		}

	case "P":
		// Show PR list view
		m.viewMode = ViewModePRList
		return m, m.fetchPRList()

	case "N":
		if m.focusRight {
			// Checkout selected PR to a clean slot
			pr := m.getSelectedPR()
			if pr == nil {
				m.errorMsg = "No PR selected"
				return m, nil
			}

			cleanSlot := m.slots.FindCleanSlot()
			if cleanSlot == nil {
				m.errorMsg = "No clean slots available"
				return m, nil
			}

			// Checkout main first, pull, then checkout PR branch
			if err := m.gitSvc.CheckoutMain(cleanSlot.Path); err != nil {
				m.errorMsg = "Failed to checkout main: " + err.Error()
				return m, nil
			}

			if err := m.gitSvc.Checkout(cleanSlot.Path, pr.HeadRefName); err != nil {
				// Branch might not exist locally, try fetching and checking out
				if err := m.githubSvc.CheckoutPR(cleanSlot.Path, pr.Number); err != nil {
					m.errorMsg = "Failed to checkout PR: " + err.Error()
					return m, nil
				}
			}

			m.gitSvc.UpdateSlotGitStatus(cleanSlot)

			if err := m.iterm.OpenInClaudeWithBadge(cleanSlot.Name, cleanSlot.Path, pr.HeadRefName); err != nil {
				m.errorMsg = err.Error()
				return m, nil
			}

			m.statusMsg = fmt.Sprintf("Checked out PR #%d to %s", pr.Number, cleanSlot.Name)
		} else {
			// New work: find clean slot, checkout main, open Claude
			cleanSlot := m.slots.FindCleanSlot()
			if cleanSlot == nil {
				m.errorMsg = "No clean slots available"
				return m, nil
			}

			// Checkout main and pull
			if err := m.gitSvc.CheckoutMain(cleanSlot.Path); err != nil {
				m.errorMsg = "Failed to checkout main: " + err.Error()
				return m, nil
			}

			// Update git status
			m.gitSvc.UpdateSlotGitStatus(cleanSlot)

			// Open Claude
			if err := m.iterm.OpenInClaudeWithBadge(cleanSlot.Name, cleanSlot.Path, cleanSlot.Git.Branch); err != nil {
				m.errorMsg = err.Error()
				return m, nil
			}

			m.statusMsg = "Started new work in " + cleanSlot.Name
		}

	case "g":
		// Git pull for selected slot
		s := m.SelectedSlot()
		if s != nil {
			if err := m.gitSvc.Pull(s.Path); err != nil {
				m.errorMsg = "Pull failed: " + err.Error()
			} else {
				m.gitSvc.UpdateSlotGitStatus(s)
				m.statusMsg = "Pulled latest for " + s.Name
			}
		}

	case "G":
		// Git push for selected slot
		s := m.SelectedSlot()
		if s != nil {
			if err := m.gitSvc.PushWithSetUpstream(s.Path); err != nil {
				m.errorMsg = "Push failed: " + err.Error()
			} else {
				m.gitSvc.UpdateSlotGitStatus(s)
				m.statusMsg = "Pushed " + s.Name
			}
		}

	case "f":
		// Fix CI workflow: get failure info and open Claude
		s := m.SelectedSlot()
		if s == nil || !s.PR.HasPR {
			m.errorMsg = "No PR for this slot"
			return m, nil
		}

		if s.PR.CIStatus != slot.CIStatusFailed {
			m.errorMsg = "CI is not failing"
			return m, nil
		}

		// Get CI failure info
		info, err := m.githubSvc.GetCIFailureInfo(s.Path, s.PR.Number)
		if err != nil {
			m.errorMsg = "Failed to get CI info: " + err.Error()
			return m, nil
		}

		// Open Claude and we'll show the info in the status
		if err := m.iterm.OpenInClaudeWithBadge(s.Name, s.Path, s.Git.Branch); err != nil {
			m.errorMsg = err.Error()
			return m, nil
		}

		m.statusMsg = "Fix CI: " + info

	case "r":
		// Manual refresh
		m.refreshing = true
		return m, m.refreshAllSlots()

	case "F":
		// Fetch all repos
		m.statusMsg = "Fetching all..."
		for _, s := range m.slots.Slots {
			m.gitSvc.Fetch(s.Path)
		}
		m.statusMsg = "Fetched all repos"
		return m, m.refreshAllSlots()

	case "S":
		// Stash changes in selected slot
		s := m.SelectedSlot()
		if s != nil {
			if !s.Git.IsDirty {
				m.errorMsg = "No changes to stash"
				return m, nil
			}
			if err := m.gitSvc.Stash(s.Path); err != nil {
				m.errorMsg = "Stash failed: " + err.Error()
			} else {
				m.gitSvc.UpdateSlotGitStatus(s)
				m.statusMsg = "Stashed changes in " + s.Name
			}
		}

	case "U":
		// Unstash (pop) in selected slot
		s := m.SelectedSlot()
		if s != nil {
			if err := m.gitSvc.StashPop(s.Path); err != nil {
				m.errorMsg = "Unstash failed: " + err.Error()
			} else {
				m.gitSvc.UpdateSlotGitStatus(s)
				m.statusMsg = "Unstashed changes in " + s.Name
			}
		}

	case "e":
		// Open in editor (VS Code)
		s := m.SelectedSlot()
		if s != nil {
			if err := m.openInEditor(s.Path); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Opened " + s.Name + " in editor"
			}
		}

	case "c":
		// Copy branch name to clipboard
		s := m.SelectedSlot()
		if s != nil {
			if err := m.copyToClipboard(s.Git.Branch); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Copied: " + s.Git.Branch
			}
		}

	case "t", "n":
		// Open new terminal tab (without claude)
		s := m.SelectedSlot()
		if s != nil {
			if err := m.iterm.OpenTerminal(s.Name, s.Path); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Opened terminal for " + s.Name
			}
		}

	case "o":
		// Open PR in browser (alias for 'p')
		s := m.SelectedSlot()
		if s != nil && s.PR.HasPR {
			if err := m.githubSvc.OpenPRInBrowser(s.Path, s.PR.Number); err != nil {
				m.errorMsg = err.Error()
			}
		}

	case "b":
		// Open server in browser - find existing tab or create new
		s := m.SelectedSlot()
		if s != nil && s.Process != nil && s.Process.Port > 0 {
			url := strings.ReplaceAll(m.cfg.Server.BrowserURL, "{port}", strconv.Itoa(s.Process.Port))
			// AppleScript to find existing Chrome tab matching the URL or localhost:port
			script := fmt.Sprintf(`
tell application "Google Chrome"
	set foundTab to false
	repeat with w in windows
		set tabIndex to 0
		repeat with t in tabs of w
			set tabIndex to tabIndex + 1
			set tabURL to URL of t
			if tabURL contains "localhost:%d" or tabURL contains ":%d" then
				set active tab index of w to tabIndex
				set index of w to 1
				activate
				set foundTab to true
				exit repeat
			end if
		end repeat
		if foundTab then exit repeat
	end repeat
	if not foundTab then
		activate
		open location "%s"
	end if
end tell`, s.Process.Port, s.Process.Port, url)
			cmd := exec.Command("osascript", "-e", script)
			if err := cmd.Start(); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = fmt.Sprintf("Opened %s in browser", url)
			}
		} else {
			m.errorMsg = "No server running"
		}

	case "?":
		m.viewMode = ViewModeHelp

	case "1", "2", "3", "4":
		// Jump to iTerm session by number
		s := m.SelectedSlot()
		if s != nil {
			idx := int(msg.String()[0] - '1')
			// Get iTerm sessions for this slot
			sessions, err := m.iterm.GetSessionsForPath(s.Name)
			if err != nil {
				m.errorMsg = err.Error()
				return m, nil
			}
			if idx < len(sessions) {
				sess := sessions[idx]
				if err := m.iterm.FocusSessionByName(sess.Name); err != nil {
					m.errorMsg = err.Error()
				} else {
					m.statusMsg = "Focused: " + sess.Name
				}
			} else {
				// No session at this index, open new Claude
				if err := m.iterm.OpenInClaudeWithBadge(s.Name, s.Path, s.Git.Branch); err != nil {
					m.errorMsg = err.Error()
				} else {
					m.statusMsg = "Opened new Claude in " + s.Name
				}
			}
		}
	}

	return m, nil
}

// handlePRListKeys handles keyboard input in PR list view
func (m Model) handlePRListKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		m.viewMode = ViewModeSlots
		return m, nil

	case "up", "k":
		if m.prSelected > 0 {
			m.prSelected--
		}

	case "down", "j":
		if m.prSelected < len(m.prList)-1 {
			m.prSelected++
		}

	case "enter":
		// Checkout PR to a clean slot
		if m.prSelected < len(m.prList) {
			pr := m.prList[m.prSelected]
			cleanSlot := m.slots.FindCleanSlot()
			if cleanSlot == nil {
				m.errorMsg = "No clean slots available"
				return m, nil
			}

			// Checkout the PR
			if err := m.githubSvc.CheckoutPR(cleanSlot.Path, pr.Number); err != nil {
				m.errorMsg = "Failed to checkout PR: " + err.Error()
				return m, nil
			}

			// Update git status
			m.gitSvc.UpdateSlotGitStatus(cleanSlot)

			// Open Claude
			if err := m.iterm.OpenInClaudeWithBadge(cleanSlot.Name, cleanSlot.Path, cleanSlot.Git.Branch); err != nil {
				m.errorMsg = err.Error()
				return m, nil
			}

			m.statusMsg = fmt.Sprintf("Checked out PR #%d to %s", pr.Number, cleanSlot.Name)
			m.viewMode = ViewModeSlots
		}

	case "o":
		// Open PR in browser
		if m.prSelected < len(m.prList) {
			pr := m.prList[m.prSelected]
			s := m.SelectedSlot()
			if s != nil {
				m.githubSvc.OpenPRInBrowser(s.Path, pr.Number)
			}
		}

	case "r":
		return m, m.fetchPRList()
	}

	return m, nil
}

// handleWindowsKeys handles keyboard input in windows view
func (m Model) handleWindowsKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "w":
		m.viewMode = ViewModeSlots
		return m, nil

	case "up", "k":
		if m.sessSelected > 0 {
			m.sessSelected--
		}

	case "down", "j":
		if m.sessSelected < len(m.allSessions)-1 {
			m.sessSelected++
		}

	case "enter":
		// Jump to selected session
		if m.sessSelected < len(m.allSessions) {
			sess := m.allSessions[m.sessSelected]
			if err := m.iterm.FocusSessionByName(sess.Name); err != nil {
				m.errorMsg = err.Error()
			} else {
				m.statusMsg = "Focused: " + sess.Name
			}
		}

	case "r":
		return m, m.fetchAllWindows()
	}

	return m, nil
}

// handleHelpKeys handles keyboard input in help view
func (m Model) handleHelpKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "?":
		m.viewMode = ViewModeSlots
	}
	return m, nil
}

// openInEditor opens a path in the default editor (VS Code)
func (m Model) openInEditor(path string) error {
	cmd := exec.Command("code", path)
	return cmd.Start()
}

// copyToClipboard copies text to the system clipboard
func (m Model) copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
