package github

import (
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/houshuang/claude-tool/internal/slot"
)

// PRInfo represents detailed PR information from gh CLI
type PRInfo struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	HeadRefName string    `json:"headRefName"`
	IsDraft     bool      `json:"isDraft"`
	State       string    `json:"state"` // OPEN, CLOSED, MERGED
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
	ReviewDecision string `json:"reviewDecision"` // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, ""
}

// CheckInfo represents a CI check
type CheckInfo struct {
	Name       string `json:"name"`
	Status     string `json:"status"`     // PENDING, QUEUED, IN_PROGRESS, COMPLETED
	Conclusion string `json:"conclusion"` // SUCCESS, FAILURE, NEUTRAL, CANCELLED, SKIPPED, TIMED_OUT
	URL        string `json:"detailsUrl"`
}

// Service provides GitHub operations via gh CLI
type Service struct{}

// NewService creates a new GitHub service
func NewService() *Service {
	return &Service{}
}

// runGH executes a gh command in the specified directory
func (s *Service) runGH(dir string, args ...string) (string, error) {
	cmd := exec.Command("gh", args...)
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// GetPRForBranch returns PR info for the current branch
func (s *Service) GetPRForBranch(dir string, branch string) (*PRInfo, error) {
	output, err := s.runGH(dir, "pr", "view", branch, "--json",
		"number,title,url,headRefName,isDraft,state,createdAt,updatedAt,author,reviewDecision")
	if err != nil {
		return nil, err
	}

	var pr PRInfo
	if err := json.Unmarshal([]byte(output), &pr); err != nil {
		return nil, err
	}

	return &pr, nil
}

// GetPRChecks returns CI check status for a PR
func (s *Service) GetPRChecks(dir string, prNumber int) ([]CheckInfo, error) {
	output, err := s.runGH(dir, "pr", "checks", strconv.Itoa(prNumber), "--json",
		"name,status,conclusion,detailsUrl")
	if err != nil {
		return nil, err
	}

	var checks []CheckInfo
	if err := json.Unmarshal([]byte(output), &checks); err != nil {
		return nil, err
	}

	return checks, nil
}

// GetCIStatus determines overall CI status from checks
func (s *Service) GetCIStatus(checks []CheckInfo) slot.CIStatus {
	if len(checks) == 0 {
		return slot.CIStatusNone
	}

	hasFailure := false
	hasPending := false

	for _, check := range checks {
		if check.Status == "COMPLETED" {
			if check.Conclusion == "FAILURE" || check.Conclusion == "TIMED_OUT" {
				hasFailure = true
			}
		} else {
			// PENDING, QUEUED, IN_PROGRESS
			hasPending = true
		}
	}

	if hasFailure {
		return slot.CIStatusFailed
	}
	if hasPending {
		return slot.CIStatusPending
	}
	return slot.CIStatusPassed
}

// ListMyPRs returns all open PRs by the current user
func (s *Service) ListMyPRs(dir string) ([]PRInfo, error) {
	output, err := s.runGH(dir, "pr", "list", "--author", "@me", "--state", "open", "--json",
		"number,title,url,headRefName,isDraft,state,createdAt,updatedAt,author,reviewDecision")
	if err != nil {
		return nil, err
	}

	var prs []PRInfo
	if err := json.Unmarshal([]byte(output), &prs); err != nil {
		return nil, err
	}

	return prs, nil
}

// ListRecentPRs returns recently opened PRs
func (s *Service) ListRecentPRs(dir string, limit int) ([]PRInfo, error) {
	output, err := s.runGH(dir, "pr", "list", "--state", "open", "--limit", strconv.Itoa(limit), "--json",
		"number,title,url,headRefName,isDraft,state,createdAt,updatedAt,author,reviewDecision")
	if err != nil {
		return nil, err
	}

	var prs []PRInfo
	if err := json.Unmarshal([]byte(output), &prs); err != nil {
		return nil, err
	}

	return prs, nil
}

// ListMergedPRs returns recently merged PRs
func (s *Service) ListMergedPRs(dir string, limit int) ([]PRInfo, error) {
	output, err := s.runGH(dir, "pr", "list", "--state", "merged", "--limit", strconv.Itoa(limit), "--json",
		"number,title,url,headRefName,isDraft,state,createdAt,updatedAt,author,reviewDecision")
	if err != nil {
		return nil, err
	}

	var prs []PRInfo
	if err := json.Unmarshal([]byte(output), &prs); err != nil {
		return nil, err
	}

	return prs, nil
}

// PRFeed contains categorized PR lists
type PRFeed struct {
	MyOpen   []PRInfo
	Recent   []PRInfo
	Merged   []PRInfo
}

// GetPRFeed fetches all PR categories
func (s *Service) GetPRFeed(dir string) (*PRFeed, error) {
	feed := &PRFeed{}

	// Fetch in parallel would be nice, but sequential is simpler
	var err error
	feed.MyOpen, err = s.ListMyPRs(dir)
	if err != nil {
		return feed, err
	}

	feed.Recent, err = s.ListRecentPRs(dir, 5)
	if err != nil {
		return feed, err
	}

	feed.Merged, err = s.ListMergedPRs(dir, 5)
	if err != nil {
		return feed, err
	}

	return feed, nil
}

// GetSlotPRStatus updates a slot's PR status
func (s *Service) GetSlotPRStatus(sl *slot.Slot) slot.PRStatus {
	status := slot.PRStatus{}

	// Get PR for current branch
	pr, err := s.GetPRForBranch(sl.Path, sl.Git.Branch)
	if err != nil {
		return status
	}

	status.HasPR = true
	status.Number = pr.Number
	status.Title = pr.Title
	status.URL = pr.URL
	status.IsDraft = pr.IsDraft
	status.ReviewState = strings.ToLower(pr.ReviewDecision)

	// Get CI status
	checks, err := s.GetPRChecks(sl.Path, pr.Number)
	if err == nil {
		status.CIStatus = s.GetCIStatus(checks)
	}

	return status
}

// UpdateSlotPRStatus updates a slot's PR status
func (s *Service) UpdateSlotPRStatus(sl *slot.Slot) {
	sl.PR = s.GetSlotPRStatus(sl)
}

// CreatePR creates a new PR for the current branch
func (s *Service) CreatePR(dir string, title string, body string, draft bool) (*PRInfo, error) {
	args := []string{"pr", "create", "--title", title, "--body", body}
	if draft {
		args = append(args, "--draft")
	}

	output, err := s.runGH(dir, args...)
	if err != nil {
		return nil, err
	}

	// The output is the PR URL, extract number
	// Parse the URL to get PR number or re-fetch
	_ = output

	// Re-fetch to get full PR info
	return s.GetPRForBranch(dir, "HEAD")
}

// GetPRComments returns comments on a PR
func (s *Service) GetPRComments(dir string, prNumber int) (string, error) {
	return s.runGH(dir, "pr", "view", strconv.Itoa(prNumber), "--comments")
}

// CheckoutPR checks out a PR's branch
func (s *Service) CheckoutPR(dir string, prNumber int) error {
	_, err := s.runGH(dir, "pr", "checkout", strconv.Itoa(prNumber))
	return err
}

// OpenPRInBrowser opens the PR in the default browser
func (s *Service) OpenPRInBrowser(dir string, prNumber int) error {
	_, err := s.runGH(dir, "pr", "view", strconv.Itoa(prNumber), "--web")
	return err
}

// GetFailedChecks returns the list of failed CI checks
func (s *Service) GetFailedChecks(dir string, prNumber int) ([]CheckInfo, error) {
	checks, err := s.GetPRChecks(dir, prNumber)
	if err != nil {
		return nil, err
	}

	var failed []CheckInfo
	for _, check := range checks {
		if check.Status == "COMPLETED" && (check.Conclusion == "FAILURE" || check.Conclusion == "TIMED_OUT") {
			failed = append(failed, check)
		}
	}
	return failed, nil
}

// GetCIFailureInfo returns a summary of CI failures for use with Claude
func (s *Service) GetCIFailureInfo(dir string, prNumber int) (string, error) {
	checks, err := s.GetFailedChecks(dir, prNumber)
	if err != nil {
		return "", err
	}

	if len(checks) == 0 {
		return "No failed checks found.", nil
	}

	var info strings.Builder
	info.WriteString("Failed CI checks:\n")
	for _, check := range checks {
		info.WriteString("- " + check.Name)
		if check.URL != "" {
			info.WriteString(" (see: " + check.URL + ")")
		}
		info.WriteString("\n")
	}

	return info.String(), nil
}
