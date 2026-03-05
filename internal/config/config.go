package config

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ServerConfig configures the dev server managed by the tool
type ServerConfig struct {
	// LaunchCommand is the shell command to start the dev server (e.g., "pnpm dev")
	LaunchCommand string `yaml:"launchCommand"`

	// BrowserURL is the URL template for opening the server in a browser.
	// Use {port} as a placeholder (e.g., "https://localhost:{port}")
	BrowserURL string `yaml:"browserUrl"`

	// PortRange is [min, max] for detecting the main server port via lsof
	PortRange [2]int `yaml:"portRange"`

	// APIPortRange is [min, max] for detecting an API server port via lsof
	APIPortRange [2]int `yaml:"apiPortRange"`

	// ProcessNames are process names to look for when detecting running servers (e.g., ["node"])
	ProcessNames []string `yaml:"processNames"`
}

// LaunchArgs returns the command split into executable and arguments
func (s *ServerConfig) LaunchArgs() (string, []string) {
	parts := strings.Fields(s.LaunchCommand)
	if len(parts) == 0 {
		return "", nil
	}
	return parts[0], parts[1:]
}

// Config represents the application configuration
type Config struct {
	// BasePath is the directory containing project checkouts
	BasePath string `yaml:"basePath"`

	// Slots defines custom slot configurations
	// Key is slot name, value is the path
	Slots map[string]string `yaml:"slots"`

	// RefreshInterval is how often to refresh data (in seconds)
	RefreshInterval int `yaml:"refreshInterval"`

	// Server configures the dev server
	Server ServerConfig `yaml:"server"`
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	return &Config{
		BasePath:        "",
		Slots:           nil,
		RefreshInterval: 5,
		Server: ServerConfig{
			BrowserURL:   "http://localhost:{port}",
			PortRange:    [2]int{3000, 10000},
			APIPortRange: [2]int{8000, 9000},
			ProcessNames: []string{"node"},
		},
	}
}

// ConfigPath returns the path to the config file
func ConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude-tool", "config.yaml")
}

// Load loads configuration from file, or returns defaults if not found
func Load() (*Config, error) {
	cfg := DefaultConfig()

	configPath := ConfigPath()
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	// Expand ~ in paths
	if len(cfg.BasePath) > 0 && cfg.BasePath[0] == '~' {
		home, _ := os.UserHomeDir()
		cfg.BasePath = filepath.Join(home, cfg.BasePath[1:])
	}

	for name, path := range cfg.Slots {
		if len(path) > 0 && path[0] == '~' {
			home, _ := os.UserHomeDir()
			cfg.Slots[name] = filepath.Join(home, path[1:])
		}
	}

	return cfg, nil
}

// Save saves the configuration to file
func (c *Config) Save() error {
	configPath := ConfigPath()

	// Ensure directory exists
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}

	return os.WriteFile(configPath, data, 0644)
}

// CreateDefaultConfig creates a default config file if it doesn't exist
func CreateDefaultConfig() error {
	configPath := ConfigPath()
	if _, err := os.Stat(configPath); err == nil {
		return nil // Already exists
	}

	cfg := DefaultConfig()
	return cfg.Save()
}

// GetSlotPaths returns a map of slot name to path
func (c *Config) GetSlotPaths() map[string]string {
	if len(c.Slots) > 0 {
		return c.Slots
	}
	return nil
}
