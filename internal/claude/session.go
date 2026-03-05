package claude

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/houshuang/claude-tool/internal/slot"
)

// SessionMessage represents a single message in a Claude session
type SessionMessage struct {
	Type      string    `json:"type"` // "user" or "assistant"
	Timestamp time.Time `json:"timestamp"`
	SessionID string    `json:"sessionId"`
}

// Session represents a Claude Code session
type Session struct {
	ID           string
	Path         string
	LastType     string    // Last message type: "user" or "assistant"
	LastTime     time.Time // Time of last message
	GitBranch    string    // Git branch when session was active
	MessageCount int       // Number of messages in session
	FileSizeKB   int64     // File size in KB (proxy for context usage)
	// Last message preview
	LastUserMsg      string // First line of last user message
	LastAssistantMsg string // First line of last assistant message
	// Actual context usage from Claude API
	InputTokens              int
	CacheCreationTokens      int
	CacheReadTokens          int
	TotalContextTokens       int
	ContextWindowSize        int
	ContextUsedPct           int
}

// Service provides Claude session operations
type Service struct {
	claudeDir string
}

// NewService creates a new Claude session service
func NewService() *Service {
	home, _ := os.UserHomeDir()
	return &Service{
		claudeDir: filepath.Join(home, ".claude", "projects"),
	}
}

// encodePathToDir encodes a path to the Claude directory format
// e.g., /Users/me/projects/myapp -> -Users-me-projects-myapp
func encodePathToDir(path string) string {
	return strings.ReplaceAll(path, "/", "-")
}

// GetProjectDir returns the Claude project directory for a slot path
func (s *Service) GetProjectDir(slotPath string) string {
	encoded := encodePathToDir(slotPath)
	return filepath.Join(s.claudeDir, encoded)
}

// GetSessions returns all sessions for a slot
func (s *Service) GetSessions(slotPath string) ([]Session, error) {
	projectDir := s.GetProjectDir(slotPath)
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var sessions []Session
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") {
			sessionID := strings.TrimSuffix(entry.Name(), ".jsonl")
			sessionPath := filepath.Join(projectDir, entry.Name())
			session, err := s.parseSession(sessionPath, sessionID)
			if err != nil {
				continue
			}
			sessions = append(sessions, session)
		}
	}

	// Sort by last activity time, most recent first
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].LastTime.After(sessions[j].LastTime)
	})

	return sessions, nil
}

// GetLatestSession returns the most recent session for a slot
func (s *Service) GetLatestSession(slotPath string) (*Session, error) {
	sessions, err := s.GetSessions(slotPath)
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return nil, nil
	}
	return &sessions[0], nil
}

// parseSession parses a session JSONL file to get the last message info
func (s *Service) parseSession(sessionPath string, sessionID string) (Session, error) {
	session := Session{
		ID:                sessionID,
		Path:              sessionPath,
		ContextWindowSize: 200000, // Default Claude context window
	}

	// Get file size
	if info, err := os.Stat(sessionPath); err == nil {
		session.FileSizeKB = info.Size() / 1024
	}

	file, err := os.Open(sessionPath)
	if err != nil {
		return session, err
	}
	defer file.Close()

	// Read all lines to count messages, find usage data, and get the last messages
	var lastLine string
	var lastUsageLine string
	var lastUserLine string
	var lastAssistantLine string
	messageCount := 0
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				if line != "" {
					lastLine = line
					messageCount++
					if strings.Contains(line, `"usage":{`) {
						lastUsageLine = line
					}
				}
				break
			}
			return session, err
		}
		if strings.TrimSpace(line) != "" {
			lastLine = line
			messageCount++
			// Track lines with usage data
			if strings.Contains(line, `"usage":{`) {
				lastUsageLine = line
			}
			// Track user and assistant messages
			if strings.Contains(line, `"type":"user"`) {
				lastUserLine = line
			} else if strings.Contains(line, `"role":"assistant"`) {
				lastAssistantLine = line
			}
		}
	}

	session.MessageCount = messageCount

	// Extract last user message content (content can be string or array)
	if lastUserLine != "" {
		session.LastUserMsg = extractMessageContent(lastUserLine, "user", 60)
	}

	// Extract last assistant message content
	if lastAssistantLine != "" {
		session.LastAssistantMsg = extractMessageContent(lastAssistantLine, "assistant", 60)
	}

	// Parse usage data from the last line that had it
	if lastUsageLine != "" {
		var usageMsg struct {
			Message struct {
				Usage struct {
					InputTokens         int `json:"input_tokens"`
					CacheCreationTokens int `json:"cache_creation_input_tokens"`
					CacheReadTokens     int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(lastUsageLine), &usageMsg); err == nil {
			session.InputTokens = usageMsg.Message.Usage.InputTokens
			session.CacheCreationTokens = usageMsg.Message.Usage.CacheCreationTokens
			session.CacheReadTokens = usageMsg.Message.Usage.CacheReadTokens
			session.TotalContextTokens = session.InputTokens + session.CacheCreationTokens + session.CacheReadTokens
			if session.ContextWindowSize > 0 {
				session.ContextUsedPct = session.TotalContextTokens * 100 / session.ContextWindowSize
				if session.ContextUsedPct > 100 {
					session.ContextUsedPct = 100
				}
			}
		}
	}

	if lastLine == "" {
		return session, nil
	}

	// Parse the last message for type/timestamp
	var msg struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		GitBranch string `json:"gitBranch"`
	}
	if err := json.Unmarshal([]byte(lastLine), &msg); err != nil {
		return session, err
	}

	session.LastType = msg.Type
	session.GitBranch = msg.GitBranch
	if msg.Timestamp != "" {
		if t, err := time.Parse(time.RFC3339, msg.Timestamp); err == nil {
			session.LastTime = t
		}
	}

	return session, nil
}

// GetClaudeState determines the Claude state for a slot
func (s *Service) GetClaudeState(sl *slot.Slot) slot.ClaudeState {
	session, err := s.GetLatestSession(sl.Path)
	if err != nil || session == nil {
		return slot.ClaudeStateNone
	}

	// If last message is from assistant, Claude is waiting for user input
	// If last message is from user, Claude is active (processing or waiting to respond)
	// If session is old (>1 hour), consider it idle

	age := time.Since(session.LastTime)
	if age > time.Hour {
		return slot.ClaudeStateIdle
	}

	if session.LastType == "assistant" {
		return slot.ClaudeStateWaiting
	}
	if session.LastType == "user" {
		return slot.ClaudeStateActive
	}

	return slot.ClaudeStateIdle
}

// UpdateSlotClaudeState updates a slot's Claude state
func (s *Service) UpdateSlotClaudeState(sl *slot.Slot) {
	sl.Claude = s.GetClaudeState(sl)
}

// GetRecentSessionCount returns the number of sessions active in the last duration
func (s *Service) GetRecentSessionCount(slotPath string, since time.Duration) (int, error) {
	sessions, err := s.GetSessions(slotPath)
	if err != nil {
		return 0, err
	}

	cutoff := time.Now().Add(-since)
	count := 0
	for _, session := range sessions {
		if session.LastTime.After(cutoff) {
			count++
		}
	}
	return count, nil
}

// GetActiveSessions returns recent Claude sessions for a slot
func (s *Service) GetActiveSessions(sl *slot.Slot, since time.Duration) []slot.ClaudeSession {
	sessions, err := s.GetSessions(sl.Path)
	if err != nil {
		return nil
	}

	cutoff := time.Now().Add(-since)
	var active []slot.ClaudeSession

	for _, sess := range sessions {
		if sess.LastTime.After(cutoff) {
			state := slot.ClaudeStateIdle
			age := time.Since(sess.LastTime)
			if age < time.Hour {
				if sess.LastType == "assistant" {
					state = slot.ClaudeStateWaiting
				} else if sess.LastType == "user" {
					state = slot.ClaudeStateActive
				}
			}

			// Use actual context usage from API if available
			contextPct := sess.ContextUsedPct
			if contextPct == 0 && sess.FileSizeKB > 0 {
				// Fallback to file size estimate if no usage data
				contextPct = int(sess.FileSizeKB * 100 / 2000)
				if contextPct > 100 {
					contextPct = 100
				}
			}

			active = append(active, slot.ClaudeSession{
				ID:               sess.ID,
				State:            state,
				LastActivity:     sess.LastTime,
				MessageCount:     sess.MessageCount,
				ContextPct:       contextPct,
				TotalTokens:      sess.TotalContextTokens,
				ContextWindow:    sess.ContextWindowSize,
				LastUserMsg:      sess.LastUserMsg,
				LastAssistantMsg: sess.LastAssistantMsg,
			})
		}

		// Limit to 3 sessions
		if len(active) >= 3 {
			break
		}
	}

	return active
}

// UpdateSlotClaudeSessions updates a slot's Claude sessions
func (s *Service) UpdateSlotClaudeSessions(sl *slot.Slot) {
	sl.ClaudeSessions = s.GetActiveSessions(sl, 24*time.Hour)
}

// firstLine returns the first line of a string, truncated to maxLen
func firstLine(s string, maxLen int) string {
	// Find first newline
	idx := strings.Index(s, "\n")
	if idx > 0 {
		s = s[:idx]
	}
	// Trim whitespace
	s = strings.TrimSpace(s)
	// Truncate
	if len(s) > maxLen {
		return s[:maxLen-1] + "…"
	}
	return s
}

// extractMessageContent extracts text content from a JSONL line
// Content can be a string or an array of content blocks
func extractMessageContent(line string, msgType string, maxLen int) string {
	// Try parsing as string content first
	var stringMsg struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(line), &stringMsg); err == nil && stringMsg.Message.Content != "" {
		return firstLine(stringMsg.Message.Content, maxLen)
	}

	// Try parsing as array content (for assistant with text blocks)
	var arrayMsg struct {
		Message struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(line), &arrayMsg); err == nil {
		for _, block := range arrayMsg.Message.Content {
			if block.Type == "text" && block.Text != "" {
				return firstLine(block.Text, maxLen)
			}
		}
	}

	return ""
}
