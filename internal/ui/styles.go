package ui

import (
	"github.com/charmbracelet/lipgloss"
)

// Colors - brighter palette
var (
	// Base colors
	colorPrimary   = lipgloss.Color("#A78BFA") // Bright purple
	colorSecondary = lipgloss.Color("#34D399") // Bright green
	colorWarning   = lipgloss.Color("#FBBF24") // Bright amber
	colorDanger    = lipgloss.Color("#F87171") // Bright red
	colorMuted     = lipgloss.Color("#9CA3AF") // Lighter gray
	colorText      = lipgloss.Color("#F9FAFB") // White-ish
	colorBg        = lipgloss.Color("#1F2937") // Dark gray
	colorBgLight   = lipgloss.Color("#4B5563") // Lighter gray
	colorCyan      = lipgloss.Color("#22D3EE") // Cyan for PR numbers

	// Status colors
	colorClean     = lipgloss.Color("#4ADE80") // Bright green
	colorDirty     = lipgloss.Color("#FBBF24") // Bright amber
	colorCIPassed  = lipgloss.Color("#4ADE80") // Bright green
	colorCIFailed  = lipgloss.Color("#F87171") // Bright red
	colorCIPending = lipgloss.Color("#60A5FA") // Bright blue
)

// Styles
var (
	// Base styles
	baseStyle = lipgloss.NewStyle().
			Foreground(colorText)

	// Title style
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimary).
			MarginBottom(1)

	// Slot card styles
	slotCardStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorMuted).
			Padding(0, 1).
			MarginBottom(0).
			Width(70)

	slotCardSelectedStyle = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(colorPrimary).
				Background(lipgloss.Color("#2D3748")).
				Padding(0, 1).
				MarginBottom(0).
				Width(70).
				Bold(true)

	// Slot name style
	slotNameStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText)

	// Branch style
	branchStyle = lipgloss.NewStyle().
			Foreground(colorSecondary)

	// Status indicators
	statusCleanStyle = lipgloss.NewStyle().
				Foreground(colorClean)

	statusDirtyStyle = lipgloss.NewStyle().
				Foreground(colorDirty)

	// CI status styles
	ciPassedStyle = lipgloss.NewStyle().
			Foreground(colorCIPassed)

	ciFailedStyle = lipgloss.NewStyle().
			Foreground(colorCIFailed)

	ciPendingStyle = lipgloss.NewStyle().
			Foreground(colorCIPending)

	ciNoneStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	// PR number style
	prNumberStyle = lipgloss.NewStyle().
			Foreground(colorCyan).
			Bold(true)

	// Claude state styles
	claudeWaitingStyle = lipgloss.NewStyle().
				Foreground(colorSecondary)

	claudeActiveStyle = lipgloss.NewStyle().
				Foreground(colorPrimary).
				Bold(true)

	claudeIdleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	// Process/port style
	portStyle = lipgloss.NewStyle().
			Foreground(colorSecondary)

	portStoppedStyle = lipgloss.NewStyle().
				Foreground(colorMuted)

	// Help bar style
	helpStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			MarginTop(1)

	// Key style in help
	keyStyle = lipgloss.NewStyle().
			Foreground(colorPrimary).
			Bold(true)

	// Error style
	errorStyle = lipgloss.NewStyle().
			Foreground(colorDanger)

	// Success style
	successStyle = lipgloss.NewStyle().
			Foreground(colorSecondary)

	// PR list styles
	prListStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1).
			MarginTop(1)

	prItemStyle = lipgloss.NewStyle().
			Padding(0, 1)

	prItemSelectedStyle = prItemStyle.
				Background(colorBgLight).
				Bold(true)

	// Status bar at bottom
	statusBarStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			MarginTop(1)
)

// Status indicators
const (
	indicatorClean   = "●"
	indicatorDirty   = "●"
	indicatorRunning = "▶"
	indicatorStopped = "■"
	indicatorCI      = "○"
	indicatorPR      = "◐"
)

// GetSlotCardStyle returns the appropriate style for a slot card
func GetSlotCardStyle(selected bool) lipgloss.Style {
	if selected {
		return slotCardSelectedStyle
	}
	return slotCardStyle
}

// RenderGitStatus renders the git dirty/clean indicator
func RenderGitStatus(dirty bool) string {
	if dirty {
		return statusDirtyStyle.Render(indicatorDirty + " dirty")
	}
	return statusCleanStyle.Render(indicatorClean + " clean")
}

// RenderCIStatus renders the CI status indicator
func RenderCIStatus(status string) string {
	switch status {
	case "passed":
		return ciPassedStyle.Render("✓ CI")
	case "failed":
		return ciFailedStyle.Render("✗ CI")
	case "pending":
		return ciPendingStyle.Render("◌ CI")
	default:
		return ciNoneStyle.Render("- CI")
	}
}

// RenderClaudeState renders the Claude state indicator
func RenderClaudeState(state string) string {
	switch state {
	case "waiting":
		return claudeWaitingStyle.Render("⏳ waiting")
	case "active":
		return claudeActiveStyle.Render("⚡ active")
	case "idle":
		return claudeIdleStyle.Render("💤 idle")
	default:
		return claudeIdleStyle.Render("- none")
	}
}

// RenderPort renders the port info
func RenderPort(port int, running bool) string {
	if running && port > 0 {
		return portStyle.Render(":" + lipgloss.NewStyle().Render(string(rune('0'+port/1000))+string(rune('0'+(port%1000)/100))+string(rune('0'+(port%100)/10))+string(rune('0'+port%10))))
	}
	if running {
		return portStyle.Render(indicatorRunning + " running")
	}
	return portStoppedStyle.Render(indicatorStopped + " stopped")
}

// RenderHelp renders the help bar
func RenderHelp(keys []string, descriptions []string) string {
	var parts []string
	for i, key := range keys {
		desc := ""
		if i < len(descriptions) {
			desc = descriptions[i]
		}
		parts = append(parts, keyStyle.Render("["+key+"]")+" "+desc)
	}
	return helpStyle.Render(lipgloss.JoinHorizontal(lipgloss.Left, parts...))
}
