package terminal

import (
	"fmt"
	"os/exec"
	"strings"
)

// ITerm provides iTerm2 integration via AppleScript
type ITerm struct{}

// NewITerm creates a new iTerm2 controller
func NewITerm() *ITerm {
	return &ITerm{}
}

// runAppleScript executes an AppleScript
func (i *ITerm) runAppleScript(script string) (string, error) {
	cmd := exec.Command("osascript", "-e", script)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// CreateTab creates a new tab with the given name and runs a command
func (i *ITerm) CreateTab(name string, workDir string, command string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    tell current window
        create tab with default profile
        tell current session
            set name to "%s"
            write text "cd %s && %s"
        end tell
    end tell
end tell
`, escapeAppleScript(name), escapeAppleScript(workDir), escapeAppleScript(command))

	_, err := i.runAppleScript(script)
	return err
}

// CreateTabWithClaude creates a tab and starts Claude Code
func (i *ITerm) CreateTabWithClaude(name string, workDir string) error {
	return i.CreateTab(name, workDir, "claude")
}

// FocusTab focuses on a tab by name
func (i *ITerm) FocusTab(name string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    activate
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s is "%s" then
                        select t
                        return "found"
                    end if
                end repeat
            end tell
        end repeat
    end tell
    return "not found"
end tell
`, escapeAppleScript(name))

	result, err := i.runAppleScript(script)
	if err != nil {
		return err
	}
	if result != "found" {
		return fmt.Errorf("tab not found: %s", name)
	}
	return nil
}

// SetTabBadge sets the badge text for a tab by name
func (i *ITerm) SetTabBadge(tabName string, badge string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s is "%s" then
                        set badge of s to "%s"
                        return
                    end if
                end repeat
            end tell
        end repeat
    end tell
end tell
`, escapeAppleScript(tabName), escapeAppleScript(badge))

	_, err := i.runAppleScript(script)
	return err
}

// GetCurrentSession returns info about the current iTerm session
func (i *ITerm) GetCurrentSession() (name string, err error) {
	script := `
tell application "iTerm2"
    tell current window
        tell current session
            return name
        end tell
    end tell
end tell
`
	return i.runAppleScript(script)
}

// SendText sends text to a session by name
func (i *ITerm) SendText(sessionName string, text string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s is "%s" then
                        tell s
                            write text "%s"
                        end tell
                        return
                    end if
                end repeat
            end tell
        end repeat
    end tell
end tell
`, escapeAppleScript(sessionName), escapeAppleScript(text))

	_, err := i.runAppleScript(script)
	return err
}

// ListTabs returns all tab names in the current window
func (i *ITerm) ListTabs() ([]string, error) {
	script := `
tell application "iTerm2"
    tell current window
        set tabNames to {}
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    set end of tabNames to name of s
                end repeat
            end tell
        end repeat
        return tabNames
    end tell
end tell
`
	output, err := i.runAppleScript(script)
	if err != nil {
		return nil, err
	}

	if output == "" {
		return nil, nil
	}

	// Parse AppleScript list format: "name1, name2, name3"
	names := strings.Split(output, ", ")
	return names, nil
}

// FindOrCreateTab finds a tab by name, or creates it if not found
func (i *ITerm) FindOrCreateTab(name string, workDir string, command string) error {
	// Try to focus existing tab
	err := i.FocusTab(name)
	if err == nil {
		return nil
	}

	// Create new tab
	return i.CreateTab(name, workDir, command)
}

// SplitPane creates a vertical split in the current tab
func (i *ITerm) SplitPane(workDir string, command string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    tell current window
        tell current session
            split vertically with default profile
        end tell
        tell current session
            write text "cd %s && %s"
        end tell
    end tell
end tell
`, escapeAppleScript(workDir), escapeAppleScript(command))

	_, err := i.runAppleScript(script)
	return err
}

// escapeAppleScript escapes a string for use in AppleScript
func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}

// OpenInClaude opens a slot in Claude Code via iTerm
func (i *ITerm) OpenInClaude(slotName string, slotPath string) error {
	return i.OpenInClaudeWithBadge(slotName, slotPath, "")
}

// OpenInClaudeWithBadge opens a slot in Claude Code via iTerm with an optional badge
// It first tries to find and focus an existing session in that path, otherwise creates new
func (i *ITerm) OpenInClaudeWithBadge(slotName string, slotPath string, badge string) error {
	badgeScript := ""
	if badge != "" {
		badgeScript = fmt.Sprintf(`set badge to "%s"`, escapeAppleScript(badge))
	}

	script := fmt.Sprintf(`
tell application "iTerm2"
    activate
    tell current window
        -- Try to find existing tab with this path (using session variable)
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    try
                        tell s
                            set sessionPath to variable named "path"
                        end tell
                        if sessionPath contains "%s" then
                            select t
                            select s
                            tell s
                                %s
                            end tell
                            return "found"
                        end if
                    end try
                end repeat
            end tell
        end repeat

        -- Not found, create new tab
        create tab with default profile
        tell current session
            write text "cd %s && claude"
            %s
        end tell
        return "created"
    end tell
end tell
`, escapeAppleScript(slotName), badgeScript, escapeAppleScript(slotPath), badgeScript)

	_, err := i.runAppleScript(script)
	return err
}

// FocusOrOpenClaude focuses an existing Claude session for the slot, or opens a new one
func (i *ITerm) FocusOrOpenClaude(slotName string, slotPath string, badge string) (focused bool, err error) {
	badgeScript := ""
	if badge != "" {
		badgeScript = fmt.Sprintf(`
                            tell s
                                set badge to "%s"
                            end tell`, escapeAppleScript(badge))
	}

	// First try to find and focus an existing session by path variable
	script := fmt.Sprintf(`
tell application "iTerm2"
    activate
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    try
                        tell s
                            set sessionPath to variable named "path"
                        end tell
                        if sessionPath contains "%s" then
                            select t
                            select s%s
                            return "found"
                        end if
                    end try
                end repeat
            end tell
        end repeat
        return "not found"
    end tell
end tell
`, escapeAppleScript(slotName), badgeScript)

	result, err := i.runAppleScript(script)
	if err != nil {
		return false, err
	}

	if result == "found" {
		return true, nil
	}

	// Not found, create new
	return false, i.CreateTabWithClaude(slotName+"-claude", slotPath)
}

// OpenServerTab opens a server tab for a slot
func (i *ITerm) OpenServerTab(slotName string, slotPath string, logFile string) error {
	tabName := fmt.Sprintf("%s-server", slotName)
	// less +F follows like tail -f, but Ctrl+C stops following to scroll, Shift+F resumes
	command := fmt.Sprintf("less +F %s", logFile)
	return i.FindOrCreateTab(tabName, slotPath, command)
}

// OpenTerminal opens a new terminal tab without running claude
func (i *ITerm) OpenTerminal(slotName string, slotPath string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    activate
    tell current window
        create tab with default profile
        tell current session
            write text "cd %s"
        end tell
    end tell
end tell
`, escapeAppleScript(slotPath))

	_, err := i.runAppleScript(script)
	return err
}

// SessionInfo represents an iTerm session
type SessionInfo struct {
	Name string
	Path string
	Tab  int
}

// GetSessionsForPath returns all sessions whose path contains the given string
func (i *ITerm) GetSessionsForPath(pathContains string) ([]SessionInfo, error) {
	script := fmt.Sprintf(`
tell application "iTerm2"
    set results to {}
    tell current window
        set tabNum to 0
        repeat with t in tabs
            set tabNum to tabNum + 1
            tell t
                repeat with s in sessions
                    try
                        tell s
                            set sessionPath to variable named "path"
                            set sessionName to name
                        end tell
                        if sessionPath contains "%s" then
                            set end of results to sessionName & "|||" & sessionPath & "|||" & tabNum
                        end if
                    end try
                end repeat
            end tell
        end repeat
    end tell
    set AppleScript's text item delimiters to ":::"
    return results as string
end tell
`, escapeAppleScript(pathContains))

	output, err := i.runAppleScript(script)
	if err != nil {
		return nil, err
	}

	if output == "" {
		return nil, nil
	}

	var sessions []SessionInfo
	for _, item := range strings.Split(output, ":::") {
		parts := strings.Split(item, "|||")
		if len(parts) >= 3 {
			tab := 0
			fmt.Sscanf(parts[2], "%d", &tab)
			sessions = append(sessions, SessionInfo{
				Name: parts[0],
				Path: parts[1],
				Tab:  tab,
			})
		}
	}
	return sessions, nil
}

// GetAllSessions returns all iTerm sessions in the current window
func (i *ITerm) GetAllSessions() ([]SessionInfo, error) {
	script := `
tell application "iTerm2"
    set results to {}
    tell current window
        set tabNum to 0
        repeat with t in tabs
            set tabNum to tabNum + 1
            tell t
                repeat with s in sessions
                    try
                        tell s
                            set sessionPath to variable named "path"
                            set sessionName to name
                        end tell
                        set end of results to sessionName & "|||" & sessionPath & "|||" & tabNum
                    end try
                end repeat
            end tell
        end repeat
    end tell
    set AppleScript's text item delimiters to ":::"
    return results as string
end tell
`
	output, err := i.runAppleScript(script)
	if err != nil {
		return nil, err
	}

	if output == "" {
		return nil, nil
	}

	var sessions []SessionInfo
	for _, item := range strings.Split(output, ":::") {
		parts := strings.Split(item, "|||")
		if len(parts) >= 3 {
			tab := 0
			fmt.Sscanf(parts[2], "%d", &tab)
			sessions = append(sessions, SessionInfo{
				Name: parts[0],
				Path: parts[1],
				Tab:  tab,
			})
		}
	}
	return sessions, nil
}

// FocusSessionByName focuses on a session by its exact name
func (i *ITerm) FocusSessionByName(name string) error {
	script := fmt.Sprintf(`
tell application "iTerm2"
    activate
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s is "%s" then
                        select t
                        select s
                        return "found"
                    end if
                end repeat
            end tell
        end repeat
    end tell
    return "not found"
end tell
`, escapeAppleScript(name))

	_, err := i.runAppleScript(script)
	return err
}

// FocusControlPanel focuses on the Claude Control Panel tab
func (i *ITerm) FocusControlPanel() error {
	script := `
tell application "iTerm2"
    activate
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s contains "Claude Control" or name of s contains "claude-tool" then
                        select t
                        select s
                        return "found"
                    end if
                end repeat
            end tell
        end repeat
    end tell
    return "not found"
end tell
`
	_, err := i.runAppleScript(script)
	return err
}

// FocusControlPanelScript returns the AppleScript for focusing the control panel
// This can be saved to a file and bound to a keyboard shortcut
func FocusControlPanelScript() string {
	return `tell application "iTerm2"
    activate
    tell current window
        repeat with t in tabs
            tell t
                repeat with s in sessions
                    if name of s contains "Claude Control" then
                        select t
                        select s
                        return
                    end if
                end repeat
            end tell
        end repeat
    end tell
end tell`
}
