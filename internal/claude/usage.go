package claude

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

// Usage represents Claude Code usage/quota information
type Usage struct {
	// Current session (resets every ~5 hours)
	SessionPct    int       // Current session percentage used (0-100)
	SessionResets time.Time // When session resets

	// Weekly limit (all models combined)
	WeeklyAllPct    int       // Weekly all models percentage used (0-100)
	WeeklyAllResets time.Time // When weekly all resets

	// Sonnet-specific weekly limit
	WeeklySonnetPct    int       // Weekly Sonnet percentage used (0-100)
	WeeklySonnetResets time.Time // When weekly Sonnet resets

	LastUpdated time.Time // When this data was captured
	Error       string    // Error message if fetch failed
}

// keychainCredentials represents the structure of Claude Code credentials
type keychainCredentials struct {
	ClaudeAiOauth struct {
		AccessToken string `json:"accessToken"`
	} `json:"claudeAiOauth"`
}

// usageAPIResponse represents the API response from /api/oauth/usage
type usageAPIResponse struct {
	FiveHour struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    *string `json:"resets_at"`
	} `json:"five_hour"`
	SevenDay struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    *string `json:"resets_at"`
	} `json:"seven_day"`
	SevenDaySonnet *struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    *string `json:"resets_at"`
	} `json:"seven_day_sonnet"`
}

// getAccessToken reads OAuth token from macOS Keychain
func getAccessToken() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("only macOS is supported for keychain access")
	}

	// Read from macOS Keychain
	cmd := exec.Command("security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to read from keychain: %w", err)
	}

	// Parse JSON credentials
	var creds keychainCredentials
	if err := json.Unmarshal(output, &creds); err != nil {
		return "", fmt.Errorf("failed to parse credentials: %w", err)
	}

	if creds.ClaudeAiOauth.AccessToken == "" {
		return "", fmt.Errorf("no access token found in credentials")
	}

	return creds.ClaudeAiOauth.AccessToken, nil
}

// CaptureUsage fetches usage data from Anthropic's OAuth usage API
func CaptureUsage() (*Usage, error) {
	usage := &Usage{
		LastUpdated: time.Now(),
	}

	// Get access token from keychain
	token, err := getAccessToken()
	if err != nil {
		usage.Error = err.Error()
		return usage, err
	}

	// Create HTTP request
	req, err := http.NewRequest("GET", "https://api.anthropic.com/api/oauth/usage", nil)
	if err != nil {
		usage.Error = err.Error()
		return usage, err
	}

	// Set required headers
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "claude-code/2.0.32")
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")

	// Make request
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		usage.Error = err.Error()
		return usage, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		usage.Error = fmt.Sprintf("API returned %d: %s", resp.StatusCode, string(body))
		return usage, fmt.Errorf(usage.Error)
	}

	// Parse response
	var apiResp usageAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		usage.Error = err.Error()
		return usage, err
	}

	// Utilization is already a percentage (0-100)
	usage.SessionPct = int(apiResp.FiveHour.Utilization)
	usage.WeeklyAllPct = int(apiResp.SevenDay.Utilization)

	// Parse reset times
	if apiResp.FiveHour.ResetsAt != nil {
		if t, err := time.Parse(time.RFC3339, *apiResp.FiveHour.ResetsAt); err == nil {
			usage.SessionResets = t
		}
	}
	if apiResp.SevenDay.ResetsAt != nil {
		if t, err := time.Parse(time.RFC3339, *apiResp.SevenDay.ResetsAt); err == nil {
			usage.WeeklyAllResets = t
		}
	}

	// Handle Sonnet usage if present
	if apiResp.SevenDaySonnet != nil {
		usage.WeeklySonnetPct = int(apiResp.SevenDaySonnet.Utilization)
		if apiResp.SevenDaySonnet.ResetsAt != nil {
			if t, err := time.Parse(time.RFC3339, *apiResp.SevenDaySonnet.ResetsAt); err == nil {
				usage.WeeklySonnetResets = t
			}
		}
	}

	return usage, nil
}

// FormatResetTime formats a reset time as a human-readable string
func FormatResetTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	now := time.Now()
	duration := t.Sub(now)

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
			return fmt.Sprintf("%dh %dm", hours, mins)
		}
		return fmt.Sprintf("%dh", hours)
	}

	// More than a day
	days := int(duration.Hours() / 24)
	hours := int(duration.Hours()) % 24
	if hours > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	return fmt.Sprintf("%dd", days)
}

// UsageCache provides cached access to usage data
type UsageCache struct {
	usage       *Usage
	lastFetch   time.Time
	minInterval time.Duration
}

// NewUsageCache creates a new usage cache with minimum refresh interval
func NewUsageCache(minInterval time.Duration) *UsageCache {
	return &UsageCache{
		minInterval: minInterval,
	}
}

// NewUsageCacheWithData creates a new usage cache pre-populated with data
func NewUsageCacheWithData(usage *Usage) *UsageCache {
	return &UsageCache{
		usage:       usage,
		lastFetch:   time.Now(),
		minInterval: 5 * time.Minute,
	}
}

// Get returns cached usage data, refreshing if stale
func (c *UsageCache) Get() *Usage {
	if c.usage == nil || time.Since(c.lastFetch) > c.minInterval {
		if usage, err := CaptureUsage(); err == nil {
			c.usage = usage
			c.lastFetch = time.Now()
		}
	}
	return c.usage
}

// GetCached returns cached usage without refreshing (may be nil)
func (c *UsageCache) GetCached() *Usage {
	return c.usage
}

// Refresh forces a refresh of usage data
func (c *UsageCache) Refresh() *Usage {
	if usage, err := CaptureUsage(); err == nil {
		c.usage = usage
		c.lastFetch = time.Now()
	}
	return c.usage
}
