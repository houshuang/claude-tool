package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/houshuang/claude-tool/internal/config"
	"github.com/houshuang/claude-tool/internal/ui"
)

// setTabName sets the iTerm tab name using escape sequences
func setTabName(name string) {
	// ESC ]1; name BEL - sets tab title
	fmt.Printf("\033]1;%s\007", name)
	// ESC ]2; name BEL - sets window title (backup)
	fmt.Printf("\033]2;%s\007", name)
}

func main() {
	// Set tab name for easy identification
	setTabName("⚡ Claude Control")

	// Parse flags
	basePath := flag.String("path", "", "Base path containing project checkouts")
	initConfig := flag.Bool("init", false, "Create default config file")
	flag.Parse()

	// Handle --init flag
	if *initConfig {
		if err := config.CreateDefaultConfig(); err != nil {
			fmt.Fprintln(os.Stderr, "Error creating config:", err)
			os.Exit(1)
		}
		fmt.Println("Created config file at:", config.ConfigPath())
		return
	}

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error loading config:", err)
		os.Exit(1)
	}

	// CLI flag overrides config
	if *basePath != "" {
		path := *basePath
		if len(path) >= 2 && path[:2] == "~/" {
			home, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error: could not expand ~")
				os.Exit(1)
			}
			path = filepath.Join(home, path[2:])
		}
		cfg.BasePath = path
		cfg.Slots = nil
	}

	// Zero-config: use current working directory if nothing configured
	if cfg.BasePath == "" && len(cfg.Slots) == 0 {
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error: could not determine working directory")
			os.Exit(1)
		}
		cfg.BasePath = cwd
	}

	model := ui.NewModelFromConfig(cfg)

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error running program:", err)
		os.Exit(1)
	}
}
