package slot

import (
	"os"
	"path/filepath"
	"time"
)

// ClaudeState represents the state of a Claude Code session
type ClaudeState string

const (
	ClaudeStateNone    ClaudeState = "none"    // No Claude session
	ClaudeStateWaiting ClaudeState = "waiting" // Waiting for user input
	ClaudeStateActive  ClaudeState = "active"  // Currently processing
	ClaudeStateIdle    ClaudeState = "idle"    // Session exists but inactive
)

// CIStatus represents the CI/CD pipeline status
type CIStatus string

const (
	CIStatusNone    CIStatus = "none"    // No CI
	CIStatusPending CIStatus = "pending" // CI running
	CIStatusPassed  CIStatus = "passed"  // CI passed
	CIStatusFailed  CIStatus = "failed"  // CI failed
)

// PRStatus represents pull request status
type PRStatus struct {
	HasPR       bool
	Number      int
	Title       string
	URL         string
	IsDraft     bool
	CIStatus    CIStatus
	ReviewState string // "approved", "changes_requested", "pending", ""
}

// ProcessInfo represents a running server instance
type ProcessInfo struct {
	PID       int
	Port      int
	APIPort   int
	StartedAt time.Time
	LogFile   string
}

// GitStatus represents the git state of a slot
type GitStatus struct {
	Branch        string
	IsDirty       bool
	Ahead         int
	Behind        int
	HasRemote     bool
	LastFetchedAt time.Time
}

// TerminalSession represents an open terminal session for a slot
type TerminalSession struct {
	Name string
	Tab  int
}

// ClaudeSession represents a Claude Code session with details
type ClaudeSession struct {
	ID               string
	State            ClaudeState
	LastActivity     time.Time
	MessageCount     int
	ContextPct       int    // Approximate % of context used (0-100)
	TotalTokens      int    // Total context tokens used
	ContextWindow    int    // Context window size (200k default)
	LastUserMsg      string // Preview of last user message
	LastAssistantMsg string // Preview of last assistant response
}

// Slot represents a single project checkout
type Slot struct {
	Name           string            // Directory name
	Path           string            // Full path to the directory
	Git            GitStatus         // Git state
	Claude         ClaudeState       // Claude Code session state
	ClaudeSessions []ClaudeSession   // Active Claude Code sessions
	PR             PRStatus          // PR/CI status
	Process        *ProcessInfo      // Running server instance (nil if not running)
	Sessions       []TerminalSession // Open terminal sessions
	LastUpdated    time.Time
}

// NewSlot creates a new slot from a directory path
func NewSlot(name, path string) *Slot {
	return &Slot{
		Name:        name,
		Path:        path,
		Git:         GitStatus{},
		Claude:      ClaudeStateNone,
		PR:          PRStatus{},
		Process:     nil,
		LastUpdated: time.Now(),
	}
}

// IsClean returns true if the slot has no uncommitted changes
func (s *Slot) IsClean() bool {
	return !s.Git.IsDirty
}

// IsRunning returns true if a server is running in this slot
func (s *Slot) IsRunning() bool {
	return s.Process != nil
}

// Exists checks if the slot directory exists
func (s *Slot) Exists() bool {
	info, err := os.Stat(s.Path)
	return err == nil && info.IsDir()
}

// HasGit checks if the slot is a git repository
func (s *Slot) HasGit() bool {
	gitDir := filepath.Join(s.Path, ".git")
	info, err := os.Stat(gitDir)
	return err == nil && info.IsDir()
}
