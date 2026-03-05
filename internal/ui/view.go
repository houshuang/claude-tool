package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/houshuang/claude-tool/internal/github"
	"github.com/houshuang/claude-tool/internal/slot"
	"github.com/mattn/go-runewidth"
)

// View renders the current state
func (m Model) View() string {
	switch m.viewMode {
	case ViewModeSlots:
		return m.renderSlotsView()
	case ViewModePRList:
		return m.renderPRListView()
	case ViewModeWindows:
		return m.renderWindowsView()
	case ViewModeHelp:
		return m.renderHelpView()
	}
	return ""
}

// renderSlotsView renders the main slots view with two columns
func (m Model) renderSlotsView() string {
	var b strings.Builder

	// Title with focus indicator
	title := "  Claude Code Dashboard"
	if !m.focusRight {
		title += " ◀ (Tab→)"
	}
	b.WriteString(titleStyle.Render(title))
	b.WriteString("\n\n")

	// Build left column (slots)
	var leftLines []string
	for i, s := range m.slots.Slots {
		selected := i == m.selected && !m.focusRight // Only show selection if left column has focus
		card := m.renderSlotCard(s, selected)
		leftLines = append(leftLines, card)
	}
	leftCol := strings.Join(leftLines, "\n")

	// Build right column (PR feed)
	rightCol := m.renderPRFeed()

	// Join columns side by side
	leftWidth := 72

	leftRows := strings.Split(leftCol, "\n")
	rightRows := strings.Split(rightCol, "\n")

	maxRows := len(leftRows)
	if len(rightRows) > maxRows {
		maxRows = len(rightRows)
	}

	for i := 0; i < maxRows; i++ {
		left := ""
		right := ""
		if i < len(leftRows) {
			left = leftRows[i]
		}
		if i < len(rightRows) {
			right = rightRows[i]
		}

		// Pad left column to fixed width
		leftVisible := visibleLen(left)
		if leftVisible < leftWidth {
			left = left + strings.Repeat(" ", leftWidth-leftVisible)
		}

		b.WriteString(left)
		b.WriteString("  ")
		b.WriteString(right)
		b.WriteString("\n")
	}

	// Status/error messages
	if m.errorMsg != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("Error: " + m.errorMsg))
	} else if m.statusMsg != "" {
		b.WriteString("\n")
		b.WriteString(successStyle.Render(m.statusMsg))
	}

	// Help bar
	b.WriteString("\n")
	b.WriteString(m.renderHelpBar())

	return b.String()
}

// renderPRFeed renders the PR feed column
func (m Model) renderPRFeed() string {
	var b strings.Builder

	header := "GitHub PRs"
	if m.focusRight {
		header = "◀ GitHub PRs (Tab←)"
	}
	b.WriteString(slotNameStyle.Render(header))
	b.WriteString("\n")

	if m.prFeed == nil {
		b.WriteString(ciNoneStyle.Render("Loading..."))
		return b.String()
	}

	idx := 0

	// My open PRs
	if len(m.prFeed.MyOpen) > 0 {
		b.WriteString(branchStyle.Render("▸ My Open PRs"))
		b.WriteString("\n")
		for _, pr := range m.prFeed.MyOpen {
			selected := m.focusRight && idx == m.prFeedIdx
			b.WriteString(m.renderPRFeedItem(pr, selected, true))
			b.WriteString("\n")
			idx++
		}
	}

	// Recent PRs
	if len(m.prFeed.Recent) > 0 {
		b.WriteString(branchStyle.Render("▸ Recent"))
		b.WriteString("\n")
		for i, pr := range m.prFeed.Recent {
			if i >= 5 {
				break
			}
			selected := m.focusRight && idx == m.prFeedIdx
			b.WriteString(m.renderPRFeedItem(pr, selected, false))
			b.WriteString("\n")
			idx++
		}
	}

	// Merged PRs
	if len(m.prFeed.Merged) > 0 {
		b.WriteString(branchStyle.Render("▸ Merged"))
		b.WriteString("\n")
		for i, pr := range m.prFeed.Merged {
			if i >= 3 {
				break
			}
			selected := m.focusRight && idx == m.prFeedIdx
			b.WriteString(m.renderPRFeedItem(pr, selected, false))
			b.WriteString("\n")
			idx++
		}
	}

	// Help for PR column
	if m.focusRight {
		b.WriteString("\n")
		b.WriteString(ciNoneStyle.Render("⏎ open  N checkout  Tab←"))
	}

	// Usage box
	b.WriteString("\n\n")
	b.WriteString(m.renderUsageBox())

	return b.String()
}

// renderUsageBox renders a compact usage summary box
func (m Model) renderUsageBox() string {
	var b strings.Builder

	b.WriteString(slotNameStyle.Render("Claude Usage"))
	b.WriteString("\n")

	// Get real usage data from cache
	usage := m.usageCache.GetCached()

	if usage == nil {
		b.WriteString(ciNoneStyle.Render("Loading..."))
		return b.String()
	}

	if usage.Error != "" {
		b.WriteString(ciFailedStyle.Render("⚠ " + truncate(usage.Error, 30)))
		return b.String()
	}

	// Helper to style percentage based on value
	pctStyle := func(pct int) func(string) string {
		if pct > 80 {
			return func(s string) string { return ciFailedStyle.Render(s) }
		} else if pct > 50 {
			return func(s string) string { return ciPendingStyle.Render(s) }
		}
		return func(s string) string { return ciPassedStyle.Render(s) }
	}

	// Session (5-hour) usage
	if usage.SessionPct > 0 || !usage.SessionResets.IsZero() {
		bar := renderContextBar(usage.SessionPct)
		style := pctStyle(usage.SessionPct)
		resetStr := ""
		if !usage.SessionResets.IsZero() {
			resetStr = " (resets " + formatResetTime(usage.SessionResets) + ")"
		}
		b.WriteString(fmt.Sprintf("5hr:    %s %s%s", bar, style(fmt.Sprintf("%d%%", usage.SessionPct)), ciNoneStyle.Render(resetStr)))
		b.WriteString("\n")
	}

	// Weekly usage (all models)
	if usage.WeeklyAllPct > 0 || !usage.WeeklyAllResets.IsZero() {
		bar := renderContextBar(usage.WeeklyAllPct)
		style := pctStyle(usage.WeeklyAllPct)
		resetStr := ""
		if !usage.WeeklyAllResets.IsZero() {
			resetStr = " (resets " + formatResetTime(usage.WeeklyAllResets) + ")"
		}
		b.WriteString(fmt.Sprintf("Weekly: %s %s%s", bar, style(fmt.Sprintf("%d%%", usage.WeeklyAllPct)), ciNoneStyle.Render(resetStr)))
		b.WriteString("\n")
	}

	// Sonnet usage (if any)
	if usage.WeeklySonnetPct > 0 {
		bar := renderContextBar(usage.WeeklySonnetPct)
		style := pctStyle(usage.WeeklySonnetPct)
		resetStr := ""
		if !usage.WeeklySonnetResets.IsZero() {
			resetStr = " (resets " + formatResetTime(usage.WeeklySonnetResets) + ")"
		}
		b.WriteString(fmt.Sprintf("Sonnet: %s %s%s", bar, style(fmt.Sprintf("%d%%", usage.WeeklySonnetPct)), ciNoneStyle.Render(resetStr)))
	}

	return b.String()
}

// formatResetTime formats a reset time relative to now
func formatResetTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	duration := time.Until(t)
	if duration < 0 {
		return "now"
	}
	if duration < time.Hour {
		return fmt.Sprintf("%dm", int(duration.Minutes()))
	}
	if duration < 24*time.Hour {
		hours := int(duration.Hours())
		mins := int(duration.Minutes()) % 60
		if mins > 0 {
			return fmt.Sprintf("%dh%dm", hours, mins)
		}
		return fmt.Sprintf("%dh", hours)
	}
	days := int(duration.Hours() / 24)
	hours := int(duration.Hours()) % 24
	if hours > 0 {
		return fmt.Sprintf("%dd%dh", days, hours)
	}
	return fmt.Sprintf("%dd", days)
}

// renderPRFeedItem renders a single PR in the feed
func (m Model) renderPRFeedItem(pr github.PRInfo, selected bool, showStatus bool) string {
	cursor := "  "
	if selected {
		cursor = keyStyle.Render("▶ ")
	}

	// Column 1: PR number (6 chars visible)
	num := padRightVisible(prNumberStyle.Render(fmt.Sprintf("#%d", pr.Number)), 6)

	// Column 2: Title (30 chars fixed, plain text)
	title := padRight(truncate(pr.Title, 30), 30)

	// Column 3: Status (8 chars visible)
	var status string
	if pr.IsDraft {
		status = ciNoneStyle.Render("draft")
	} else if pr.State == "MERGED" {
		status = ciPassedStyle.Render("✓merged")
	} else if showStatus {
		switch pr.ReviewDecision {
		case "APPROVED":
			status = ciPassedStyle.Render("✓ok")
		case "CHANGES_REQUESTED":
			status = ciFailedStyle.Render("✗chgs")
		case "REVIEW_REQUIRED":
			status = ciPendingStyle.Render("○review")
		default:
			status = ciNoneStyle.Render("○pend")
		}
	} else {
		status = ""
	}
	status = padRightVisible(status, 8)

	// Column 4: Time (3 chars visible)
	timeStr := padRightVisible(ciNoneStyle.Render(formatTimeAgo(pr.UpdatedAt)), 3)

	// Column 5: Author (12 chars visible)
	author := padRightVisible(ciNoneStyle.Render("@"+truncate(pr.Author.Login, 10)), 12)

	line := fmt.Sprintf("%s %s %s %s %s", num, title, status, timeStr, author)
	if selected {
		return cursor + prItemSelectedStyle.Render(line)
	}
	return cursor + line
}

// formatTimeAgo formats a time as "2h", "3d", etc.
func formatTimeAgo(t time.Time) string {
	d := time.Since(t)
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// visibleLen returns the visible display width of a string (excluding ANSI codes)
// Accounts for wide characters like emojis which take 2 cells
func visibleLen(s string) int {
	inEscape := false
	width := 0
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
		} else if inEscape {
			if r == 'm' {
				inEscape = false
			}
		} else {
			width += runewidth.RuneWidth(r)
		}
	}
	return width
}

// twoColumn creates a two-column layout with labels
func twoColumn(leftLabel, leftValue, rightLabel, rightValue string, totalWidth int) string {
	colWidth := totalWidth / 2
	left := ciNoneStyle.Render(padRight(leftLabel, 8)) + leftValue
	right := ciNoneStyle.Render(padRight(rightLabel, 10)) + rightValue
	return padRightVisible(left, colWidth) + right
}

// formatTokens formats token count as "150k" or "1.2M"
func formatTokens(tokens int) string {
	if tokens >= 1000000 {
		return fmt.Sprintf("%.1fM", float64(tokens)/1000000)
	}
	if tokens >= 1000 {
		return fmt.Sprintf("%dk", tokens/1000)
	}
	return fmt.Sprintf("%d", tokens)
}

// renderSlotCard renders a single slot card with grid layout
func (m Model) renderSlotCard(s *slot.Slot, selected bool) string {
	style := GetSlotCardStyle(selected)
	const cardWidth = 66

	var lines []string

	// Line 1: Name + Branch
	name := slotNameStyle.Render(fmt.Sprintf("%-10s", s.Name))
	branch := branchStyle.Render(truncate(s.Git.Branch, 50))
	lines = append(lines, name+"  "+branch)

	// Line 2: Separator
	separator := ciNoneStyle.Render(strings.Repeat("─", cardWidth))
	lines = append(lines, separator)

	// Line 3: Git status | Server status
	gitStatus := statusCleanStyle.Render("● clean")
	if s.Git.IsDirty {
		gitStatus = statusDirtyStyle.Render("● dirty")
	}
	// Add sync status
	if s.Git.Ahead > 0 && s.Git.Behind > 0 {
		gitStatus += " " + statusDirtyStyle.Render(fmt.Sprintf("↑%d↓%d", s.Git.Ahead, s.Git.Behind))
	} else if s.Git.Ahead > 0 {
		gitStatus += " " + statusDirtyStyle.Render(fmt.Sprintf("↑%d", s.Git.Ahead))
	} else if s.Git.Behind > 0 {
		gitStatus += " " + statusDirtyStyle.Render(fmt.Sprintf("↓%d", s.Git.Behind))
	}

	serverStatus := ciNoneStyle.Render("—")
	if s.Process != nil && s.Process.Port > 0 {
		serverStatus = portStyle.Render(fmt.Sprintf("▶ :%d", s.Process.Port))
	}
	lines = append(lines, twoColumn("Git", gitStatus, "Server", serverStatus, cardWidth))

	// Line 4: Claude state | CI status
	// Find the best Claude session to show status for
	var claudeStatus string
	var bestClaude *slot.ClaudeSession
	if len(s.ClaudeSessions) > 0 {
		bestClaude = &s.ClaudeSessions[0]
		switch bestClaude.State {
		case slot.ClaudeStateActive:
			claudeStatus = claudeActiveStyle.Render("⚡ active")
		case slot.ClaudeStateWaiting:
			claudeStatus = claudeWaitingStyle.Render("⏳ waiting")
		default:
			claudeStatus = claudeIdleStyle.Render("💤 idle")
		}
	} else {
		claudeStatus = ciNoneStyle.Render("—")
	}

	isMainBranch := s.Git.Branch == "main" || s.Git.Branch == "master"
	ciStatus := ciNoneStyle.Render("—")
	if s.PR.HasPR && !isMainBranch {
		switch s.PR.CIStatus {
		case "passed":
			ciStatus = ciPassedStyle.Render("✓") + " " + prNumberStyle.Render(fmt.Sprintf("#%d", s.PR.Number))
		case "failed":
			ciStatus = ciFailedStyle.Render("✗") + " " + prNumberStyle.Render(fmt.Sprintf("#%d", s.PR.Number))
		case "pending":
			ciStatus = ciPendingStyle.Render("◌") + " " + prNumberStyle.Render(fmt.Sprintf("#%d", s.PR.Number))
		default:
			ciStatus = prNumberStyle.Render(fmt.Sprintf("#%d", s.PR.Number))
		}
		if s.PR.IsDraft {
			ciStatus += ciNoneStyle.Render(" draft")
		}
	}
	lines = append(lines, twoColumn("Claude", claudeStatus, "CI", ciStatus, cardWidth))

	// Line 5: Separator
	lines = append(lines, separator)

	// Line 6: PR title (if exists, skip if on main branch)
	if s.PR.HasPR && s.PR.Title != "" && !isMainBranch {
		prLine := ciNoneStyle.Render(padRight("PR", 8)) + truncate(s.PR.Title, cardWidth-8)
		lines = append(lines, prLine)
	}

	// Line 7: Context bar + tokens + last message (if Claude session exists)
	if bestClaude != nil {
		// Context bar
		bar := renderContextBar(bestClaude.ContextPct)

		// Token display (e.g., "150k/200k")
		usedTokens := formatTokens(bestClaude.TotalTokens)
		windowTokens := formatTokens(bestClaude.ContextWindow)
		tokenStr := fmt.Sprintf("%s/%s", usedTokens, windowTokens)

		// Last message preview
		lastMsg := bestClaude.LastUserMsg
		if lastMsg == "" {
			lastMsg = bestClaude.LastAssistantMsg
		}
		msgPreview := ""
		if lastMsg != "" {
			msgPreview = "  ▸ " + truncate(lastMsg, 30)
		}

		ctxLine := ciNoneStyle.Render(padRight("Ctx", 8)) + bar + " " + ciNoneStyle.Render(tokenStr+msgPreview)
		lines = append(lines, ctxLine)
	}

	// Line 8: Separator before terminals (if any)
	if len(s.Sessions) > 0 {
		lines = append(lines, separator)
	}

	// Terminal sessions
	for i, term := range s.Sessions {
		if i >= 4 {
			break
		}
		key := keyStyle.Render(fmt.Sprintf("[%d]", i+1))
		shortName := truncate(term.Name, 58)
		lines = append(lines, key+" "+ciNoneStyle.Render(shortName))
	}

	content := strings.Join(lines, "\n")
	return style.Render(content)
}

// renderHelpBar renders the bottom help bar
func (m Model) renderHelpBar() string {
	keys := []struct {
		key  string
		desc string
	}{
		{"↑↓", "nav"},
		{"Tab", "col"},
		{"⏎", "term"},
		{"C", "claude"},
		{"N", "checkout"},
		{"e", "editor"},
		{"l/s", "server"},
		{"b", "browser"},
		{"g/G", "git"},
		{"?", "help"},
	}

	var parts []string
	for _, k := range keys {
		parts = append(parts, keyStyle.Render(k.key)+" "+k.desc)
	}

	return helpStyle.Render(strings.Join(parts, "  "))
}

// renderPRListView renders the PR list view
func (m Model) renderPRListView() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("  My Open Pull Requests"))
	b.WriteString("\n\n")

	if len(m.prList) == 0 {
		b.WriteString(baseStyle.Render("  No open PRs found"))
		b.WriteString("\n")
	} else {
		for i, pr := range m.prList {
			selected := i == m.prSelected
			item := m.renderPRItem(pr, selected)
			b.WriteString(item)
			b.WriteString("\n")
		}
	}

	// Status/error messages
	if m.errorMsg != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("Error: " + m.errorMsg))
	} else if m.statusMsg != "" {
		b.WriteString("\n")
		b.WriteString(successStyle.Render(m.statusMsg))
	}

	// Help
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(
		keyStyle.Render("↑↓")+" nav  "+
			keyStyle.Render("⏎")+" checkout  "+
			keyStyle.Render("o")+" open  "+
			keyStyle.Render("r")+" refresh  "+
			keyStyle.Render("esc")+" back",
	))

	return b.String()
}

// renderPRItem renders a single PR list item
func (m Model) renderPRItem(pr github.PRInfo, selected bool) string {
	cursor := "  "
	if selected {
		cursor = keyStyle.Render("▶ ")
	}

	// Column 1: PR number (fixed width)
	number := prNumberStyle.Render(fmt.Sprintf("#%-5d", pr.Number))

	// Column 2: Title (fixed width)
	title := padRight(truncate(pr.Title, 50), 50)

	// Column 3: Branch (fixed width)
	branch := branchStyle.Render(padRight(truncate(pr.HeadRefName, 25), 25))

	// Column 4: Draft/Status indicator (fixed width)
	var status string
	if pr.IsDraft {
		status = ciNoneStyle.Render("draft  ")
	} else {
		switch pr.ReviewDecision {
		case "APPROVED":
			status = ciPassedStyle.Render("✓ ok   ")
		case "CHANGES_REQUESTED":
			status = ciFailedStyle.Render("✗ chgs ")
		case "REVIEW_REQUIRED":
			status = ciPendingStyle.Render("◌ revw ")
		default:
			status = ciNoneStyle.Render("◌ pend ")
		}
	}

	// Column 5: Time since update
	timeAgo := ciNoneStyle.Render(padRight(formatTimeAgo(pr.UpdatedAt), 4))

	line := fmt.Sprintf("%s%s  %s  %s  %s", number, title, branch, status, timeAgo)
	if selected {
		return cursor + prItemSelectedStyle.Render(line)
	}
	return cursor + line
}

// renderWindowsView renders the windows/sessions view
func (m Model) renderWindowsView() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("  Open Terminal Sessions"))
	b.WriteString("\n\n")

	if len(m.allSessions) == 0 {
		b.WriteString(baseStyle.Render("  No sessions found"))
		b.WriteString("\n")
	} else {
		for i, sess := range m.allSessions {
			selected := i == m.sessSelected
			style := prItemStyle
			if selected {
				style = prItemSelectedStyle
			}

			tabNum := fmt.Sprintf("[%d]", sess.Tab)
			name := truncate(sess.Name, 30)
			path := ciNoneStyle.Render(truncate(sess.Path, 40))

			line := fmt.Sprintf("%s %s  %s", keyStyle.Render(tabNum), name, path)
			b.WriteString(style.Render(line))
			b.WriteString("\n")
		}
	}

	// Status/error messages
	if m.errorMsg != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("Error: " + m.errorMsg))
	} else if m.statusMsg != "" {
		b.WriteString("\n")
		b.WriteString(successStyle.Render(m.statusMsg))
	}

	// Help
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(
		keyStyle.Render("↑↓")+" nav  "+
			keyStyle.Render("⏎")+" jump  "+
			keyStyle.Render("r")+" refresh  "+
			keyStyle.Render("esc")+" back",
	))

	return b.String()
}

// renderHelpView renders the help view
func (m Model) renderHelpView() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("  Keyboard Shortcuts"))
	b.WriteString("\n\n")

	sections := []struct {
		title string
		keys  []struct {
			key  string
			desc string
		}
	}{
		{
			title: "Navigation",
			keys: []struct {
				key  string
				desc string
			}{
				{"↑/k", "Move up"},
				{"↓/j", "Move down"},
				{"Enter", "Open terminal for selected slot"},
				{"C", "Open Claude for selected slot"},
				{"e", "Open in editor (VS Code)"},
				{"c", "Copy branch name to clipboard"},
				{"q", "Quit"},
			},
		},
		{
			title: "Server",
			keys: []struct {
				key  string
				desc string
			}{
				{"l", "Launch dev server"},
				{"L", "View server logs in new tab"},
				{"s", "Stop dev server"},
			},
		},
		{
			title: "Git",
			keys: []struct {
				key  string
				desc string
			}{
				{"g", "Git pull"},
				{"G", "Git push (with upstream)"},
				{"F", "Fetch all repos"},
				{"S", "Stash changes"},
				{"U", "Unstash (pop) changes"},
			},
		},
		{
			title: "GitHub",
			keys: []struct {
				key  string
				desc string
			}{
				{"b", "Open localhost in browser"},
				{"p", "Open PR in browser"},
				{"P", "Show all my open PRs"},
				{"f", "Fix CI (open Claude with failure info)"},
			},
		},
		{
			title: "Workflows",
			keys: []struct {
				key  string
				desc string
			}{
				{"N", "New work (checkout main, open Claude)"},
				{"r", "Refresh all data"},
			},
		},
	}

	for _, section := range sections {
		b.WriteString(slotNameStyle.Render(section.title))
		b.WriteString("\n")
		for _, k := range section.keys {
			b.WriteString(fmt.Sprintf("  %s  %s\n", keyStyle.Render(padRight(k.key, 8)), k.desc))
		}
		b.WriteString("\n")
	}

	b.WriteString(helpStyle.Render("Press ? or esc to close"))

	return b.String()
}

// Helper functions

func truncate(s string, maxWidth int) string {
	w := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if w+rw > maxWidth-1 { // Leave room for ellipsis
			return s[:i] + "…"
		}
		w += rw
	}
	return s
}

func padRight(s string, width int) string {
	sw := runewidth.StringWidth(s)
	if sw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-sw)
}

// padRightVisible pads a string to a fixed visible width, accounting for ANSI codes
func padRightVisible(s string, width int) string {
	visible := visibleLen(s)
	if visible >= width {
		return s
	}
	return s + strings.Repeat(" ", width-visible)
}

// renderContextBar renders a visual context usage bar
func renderContextBar(pct int) string {
	width := 8
	filled := pct * width / 100
	if filled > width {
		filled = width
	}

	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)

	// Color based on usage
	if pct > 80 {
		return ciFailedStyle.Render(bar)
	} else if pct > 50 {
		return ciPendingStyle.Render(bar)
	}
	return ciPassedStyle.Render(bar)
}

