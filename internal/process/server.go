package process

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/houshuang/claude-tool/internal/config"
	"github.com/houshuang/claude-tool/internal/slot"
)

// Manager handles dev server process lifecycle
type Manager struct {
	logDir    string
	processes map[string]*RunningProcess
	cfg       *config.ServerConfig
	basePath  string
}

// RunningProcess tracks a running server instance
type RunningProcess struct {
	Slot      string
	Cmd       *exec.Cmd
	PID       int
	Port      int
	APIPort   int
	StartedAt time.Time
	LogFile   string
}

// NewManager creates a new process manager
func NewManager(serverCfg *config.ServerConfig, basePath string) *Manager {
	home, _ := os.UserHomeDir()
	logDir := filepath.Join(home, ".claude-tool", "logs")
	os.MkdirAll(logDir, 0755)

	return &Manager{
		logDir:    logDir,
		processes: make(map[string]*RunningProcess),
		cfg:       serverCfg,
		basePath:  basePath,
	}
}

// GetLogDir returns the log directory path
func (m *Manager) GetLogDir() string {
	return m.logDir
}

// LaunchServer starts a dev server instance for a slot
func (m *Manager) LaunchServer(sl *slot.Slot) (*RunningProcess, error) {
	if m.IsRunning(sl.Name) {
		return m.processes[sl.Name], nil
	}

	if m.cfg.LaunchCommand == "" {
		return nil, fmt.Errorf("no server.launchCommand configured")
	}

	// Create log file
	logFile := filepath.Join(m.logDir, fmt.Sprintf("%s-server.log", sl.Name))
	logF, err := os.Create(logFile)
	if err != nil {
		return nil, fmt.Errorf("failed to create log file: %w", err)
	}

	// Start server using configured command
	exe, args := m.cfg.LaunchArgs()
	cmd := exec.Command(exe, args...)
	cmd.Dir = sl.Path
	cmd.Stdout = logF
	cmd.Stderr = logF

	// Set process group so we can kill children
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	if err := cmd.Start(); err != nil {
		logF.Close()
		return nil, fmt.Errorf("failed to start server: %w", err)
	}

	proc := &RunningProcess{
		Slot:      sl.Name,
		Cmd:       cmd,
		PID:       cmd.Process.Pid,
		StartedAt: time.Now(),
		LogFile:   logFile,
	}

	m.processes[sl.Name] = proc

	// Update slot
	sl.Process = &slot.ProcessInfo{
		PID:       proc.PID,
		StartedAt: proc.StartedAt,
		LogFile:   proc.LogFile,
	}

	// Start goroutine to wait for process exit
	go func() {
		cmd.Wait()
		delete(m.processes, sl.Name)
		sl.Process = nil
		logF.Close()
	}()

	// Try to detect ports from log output
	go m.detectPorts(proc, sl)

	return proc, nil
}

// detectPorts monitors log file to detect server ports
func (m *Manager) detectPorts(proc *RunningProcess, sl *slot.Slot) {
	// Wait a bit for the server to start
	time.Sleep(2 * time.Second)

	file, err := os.Open(proc.LogFile)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	portRegex := regexp.MustCompile(`(?:localhost|127\.0\.0\.1):(\d+)`)

	for scanner.Scan() {
		line := scanner.Text()
		matches := portRegex.FindAllStringSubmatch(line, -1)
		for _, match := range matches {
			if len(match) > 1 {
				port, _ := strconv.Atoi(match[1])
				portMin, portMax := m.cfg.PortRange[0], m.cfg.PortRange[1]
				apiMin, apiMax := m.cfg.APIPortRange[0], m.cfg.APIPortRange[1]
				if port >= portMin && port < portMax {
					proc.Port = port
					if sl.Process != nil {
						sl.Process.Port = port
					}
				} else if port >= apiMin && port < apiMax {
					proc.APIPort = port
					if sl.Process != nil {
						sl.Process.APIPort = port
					}
				}
			}
		}
		// Stop after finding ports or reading enough lines
		if proc.Port > 0 && proc.APIPort > 0 {
			break
		}
	}
}

// StopServer stops a running server instance
func (m *Manager) StopServer(slotName string) error {
	proc, exists := m.processes[slotName]
	if !exists {
		return nil
	}

	// Kill the process group
	if proc.Cmd.Process != nil {
		// Kill process group (negative PID)
		syscall.Kill(-proc.PID, syscall.SIGTERM)

		// Wait a bit then force kill if needed
		time.AfterFunc(5*time.Second, func() {
			if m.IsRunning(slotName) {
				syscall.Kill(-proc.PID, syscall.SIGKILL)
			}
		})
	}

	return nil
}

// IsRunning checks if a slot has a running server instance
func (m *Manager) IsRunning(slotName string) bool {
	proc, exists := m.processes[slotName]
	if !exists {
		return false
	}

	// Check if process is still running
	if proc.Cmd.ProcessState != nil && proc.Cmd.ProcessState.Exited() {
		delete(m.processes, slotName)
		return false
	}

	return true
}

// GetProcess returns the running process for a slot
func (m *Manager) GetProcess(slotName string) *RunningProcess {
	return m.processes[slotName]
}

// DetectRunningServers scans for already-running server instances
func (m *Manager) DetectRunningServers(slots []*slot.Slot) {
	output, err := exec.Command("lsof", "-i", "-P").Output()
	if err != nil {
		return
	}

	portMin, portMax := m.cfg.PortRange[0], m.cfg.PortRange[1]

	// Build a map of port -> PID for LISTEN sockets
	alivePIDs := make(map[int]bool)
	pidPorts := make(map[int]int)
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if !strings.Contains(line, "LISTEN") {
			continue
		}

		// Check if line matches any configured process name
		matchesProcess := false
		for _, name := range m.cfg.ProcessNames {
			if strings.Contains(line, name) {
				matchesProcess = true
				break
			}
		}
		if !matchesProcess {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}
		pid, _ := strconv.Atoi(fields[1])
		alivePIDs[pid] = true
		portField := fields[8]

		if idx := strings.LastIndex(portField, ":"); idx >= 0 {
			portStr := portField[idx+1:]
			port, _ := strconv.Atoi(portStr)
			if port >= portMin && port < portMax {
				if _, exists := pidPorts[pid]; !exists {
					pidPorts[pid] = port
				}
			}
		}
	}

	// First, clear processes for PIDs that are no longer alive
	for _, sl := range slots {
		if sl.Process != nil && !alivePIDs[sl.Process.PID] {
			sl.Process = nil
		}
	}

	// For each PID with a port, get the cwd and match to slots
	for pid, port := range pidPorts {
		// Get working directory using lsof
		cwdOutput, err := exec.Command("lsof", "-p", strconv.Itoa(pid), "-Fn").Output()
		if err != nil {
			continue
		}

		var cwd string
		for _, line := range strings.Split(string(cwdOutput), "\n") {
			if !strings.HasPrefix(line, "n") {
				continue
			}
			path := line[1:]
			// Match against known slot paths
			for _, sl := range slots {
				if strings.HasPrefix(path, sl.Path) {
					cwd = path
					break
				}
			}
			if cwd != "" {
				break
			}
		}

		if cwd == "" {
			continue
		}

		// Match cwd to a slot
		for _, sl := range slots {
			if strings.HasPrefix(cwd, sl.Path) {
				// Found a match - this slot has a server running
				// Only set if slot doesn't already have a running process with same port
				if sl.Process == nil {
					sl.Process = &slot.ProcessInfo{
						PID:       pid,
						Port:      port,
						StartedAt: time.Now(), // We don't know actual start time
					}
				} else if sl.Process.Port != port && sl.Process.PID != pid {
					// Different process found - only update if current PID is dead
					if !alivePIDs[sl.Process.PID] {
						sl.Process = &slot.ProcessInfo{
							PID:       pid,
							Port:      port,
							StartedAt: time.Now(),
						}
					}
				}
				break
			}
		}
	}
}

// GetLogPath returns the log file path for a slot
func (m *Manager) GetLogPath(slotName string) string {
	return filepath.Join(m.logDir, fmt.Sprintf("%s-server.log", slotName))
}

// TailLog returns the last n lines of a slot's log file
func (m *Manager) TailLog(slotName string, lines int) (string, error) {
	logPath := m.GetLogPath(slotName)
	cmd := exec.Command("tail", "-n", strconv.Itoa(lines), logPath)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}
