package git

import (
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/houshuang/claude-tool/internal/slot"
)

// Service provides git operations
type Service struct{}

// NewService creates a new git service
func NewService() *Service {
	return &Service{}
}

// runGit executes a git command in the specified directory
func (s *Service) runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// GetBranch returns the current branch name
func (s *Service) GetBranch(dir string) (string, error) {
	return s.runGit(dir, "rev-parse", "--abbrev-ref", "HEAD")
}

// IsDirty checks if there are uncommitted changes
func (s *Service) IsDirty(dir string) (bool, error) {
	output, err := s.runGit(dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return len(output) > 0, nil
}

// GetAheadBehind returns how many commits ahead/behind the remote branch
func (s *Service) GetAheadBehind(dir string) (ahead int, behind int, err error) {
	// Get the tracking branch
	upstream, err := s.runGit(dir, "rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		// No upstream configured
		return 0, 0, nil
	}

	// Get ahead count
	aheadStr, err := s.runGit(dir, "rev-list", "--count", upstream+"..HEAD")
	if err != nil {
		return 0, 0, err
	}
	ahead, _ = strconv.Atoi(aheadStr)

	// Get behind count
	behindStr, err := s.runGit(dir, "rev-list", "--count", "HEAD.."+upstream)
	if err != nil {
		return ahead, 0, err
	}
	behind, _ = strconv.Atoi(behindStr)

	return ahead, behind, nil
}

// HasRemote checks if there's a remote configured
func (s *Service) HasRemote(dir string) (bool, error) {
	output, err := s.runGit(dir, "remote")
	if err != nil {
		return false, err
	}
	return len(output) > 0, nil
}

// GetRemoteURL returns the origin remote URL
func (s *Service) GetRemoteURL(dir string) (string, error) {
	return s.runGit(dir, "remote", "get-url", "origin")
}

// Fetch fetches from origin
func (s *Service) Fetch(dir string) error {
	_, err := s.runGit(dir, "fetch", "--quiet")
	return err
}

// Pull pulls from the remote
func (s *Service) Pull(dir string) error {
	_, err := s.runGit(dir, "pull", "--quiet")
	return err
}

// Checkout checks out a branch
func (s *Service) Checkout(dir string, branch string) error {
	_, err := s.runGit(dir, "checkout", branch)
	return err
}

// CheckoutMain checks out main and pulls latest
func (s *Service) CheckoutMain(dir string) error {
	// Try 'main' first, then 'master'
	err := s.Checkout(dir, "main")
	if err != nil {
		err = s.Checkout(dir, "master")
		if err != nil {
			return err
		}
	}
	return s.Pull(dir)
}

// CreateBranch creates a new branch
func (s *Service) CreateBranch(dir string, branch string) error {
	_, err := s.runGit(dir, "checkout", "-b", branch)
	return err
}

// Push pushes to the remote
func (s *Service) Push(dir string) error {
	_, err := s.runGit(dir, "push")
	return err
}

// PushWithSetUpstream pushes and sets upstream
func (s *Service) PushWithSetUpstream(dir string) error {
	branch, err := s.GetBranch(dir)
	if err != nil {
		return err
	}
	_, err = s.runGit(dir, "push", "-u", "origin", branch)
	return err
}

// GetStatus returns the full git status for a slot
func (s *Service) GetStatus(sl *slot.Slot) (slot.GitStatus, error) {
	status := slot.GitStatus{
		LastFetchedAt: time.Now(),
	}

	// Get branch
	branch, err := s.GetBranch(sl.Path)
	if err != nil {
		return status, err
	}
	status.Branch = branch

	// Check dirty state
	dirty, err := s.IsDirty(sl.Path)
	if err != nil {
		return status, err
	}
	status.IsDirty = dirty

	// Check remote
	hasRemote, err := s.HasRemote(sl.Path)
	if err != nil {
		return status, err
	}
	status.HasRemote = hasRemote

	// Get ahead/behind
	if hasRemote {
		ahead, behind, err := s.GetAheadBehind(sl.Path)
		if err == nil {
			status.Ahead = ahead
			status.Behind = behind
		}
	}

	return status, nil
}

// UpdateSlotGitStatus updates a slot's git status
func (s *Service) UpdateSlotGitStatus(sl *slot.Slot) error {
	status, err := s.GetStatus(sl)
	if err != nil {
		return err
	}
	sl.Git = status
	sl.LastUpdated = time.Now()
	return nil
}

// Stash stashes current changes
func (s *Service) Stash(dir string) error {
	_, err := s.runGit(dir, "stash", "push", "-m", "claude-tool stash")
	return err
}

// StashPop pops the most recent stash
func (s *Service) StashPop(dir string) error {
	_, err := s.runGit(dir, "stash", "pop")
	return err
}
