# claude-tool

A terminal dashboard for managing multiple Claude Code sessions across parallel git repositories. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Features

- **Auto-discover** git repos in the current directory (zero config)
- **Monitor Claude Code sessions** — active/waiting/idle state, context usage bars, token counts
- **GitHub PR integration** — PR status, CI results, review state, and a PR feed column
- **Dev server management** — launch, stop, and detect running servers per project
- **Git operations** — pull, push, fetch, stash, checkout from the dashboard
- **iTerm2 integration** — open terminals, focus sessions, set tab badges (macOS)

## Install

```bash
go install github.com/houshuang/claude-tool@latest
```

Or build from source:

```bash
git clone https://github.com/houshuang/claude-tool
cd claude-tool
go build -o claude-tool .
```

## Quick Start

```bash
# Navigate to a directory containing multiple git repos
cd ~/projects
claude-tool
```

The tool scans subdirectories for git repos and shows them in a dashboard. No config needed.

## Configuration (Optional)

Create `~/.claude-tool/config.yaml` for customization:

```yaml
# Explicit base path (overrides CWD)
basePath: ~/projects

# Or map custom names to specific paths
slots:
  frontend: ~/projects/web-app
  backend: ~/projects/api-server
  shared: ~/projects/shared-lib

# Auto-refresh interval in seconds (default: 5)
refreshInterval: 5

# Dev server settings
server:
  launchCommand: "pnpm dev"
  browserUrl: "http://localhost:{port}"
  portRange: [3000, 10000]
  apiPortRange: [8000, 9000]
  processNames: ["node"]
```

Generate a default config:

```bash
claude-tool --init
```

Override base path from the command line:

```bash
claude-tool --path ~/other-projects
```

## Keyboard Shortcuts

### Navigation

| Key | Action |
|-----|--------|
| `↑/k` `↓/j` | Navigate slots or PR list |
| `Tab` | Toggle focus between slots and PR column |
| `Enter` | Open terminal for selected slot |
| `C` | Open/focus Claude Code for selected slot |
| `e` | Open in VS Code |
| `c` | Copy branch name to clipboard |
| `1-4` | Jump to terminal session by number |
| `?` | Show help |
| `q` | Quit |

### Server

| Key | Action |
|-----|--------|
| `l` | Launch dev server |
| `L` | View server logs in new tab |
| `s` | Stop dev server |
| `b` | Open localhost in browser |

### Git

| Key | Action |
|-----|--------|
| `g` | Git pull |
| `G` | Git push (with set-upstream) |
| `F` | Fetch all repos |
| `S` | Stash changes |
| `U` | Unstash (pop) changes |

### GitHub

| Key | Action |
|-----|--------|
| `p` | Open PR in browser |
| `P` | Show all my open PRs |
| `N` | New work (checkout main in clean slot) |
| `f` | Fix CI (get failure info, open Claude) |

## Requirements

- **macOS** — iTerm2 integration uses AppleScript
- **[gh CLI](https://cli.github.com/)** — for GitHub PR/CI features
- **[Claude Code](https://docs.anthropic.com/en/docs/claude-code/overview)** — for session monitoring

## License

MIT
