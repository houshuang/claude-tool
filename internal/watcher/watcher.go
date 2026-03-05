package watcher

import (
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// ChangeEvent represents a file system change
type ChangeEvent struct {
	SlotName string
	Path     string
	Time     time.Time
}

// Watcher watches git directories for changes
type Watcher struct {
	watcher  *fsnotify.Watcher
	Events   chan ChangeEvent
	Errors   chan error
	slotDirs map[string]string // path -> slot name
	done     chan struct{}
}

// New creates a new file system watcher
func New() (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	w := &Watcher{
		watcher:  fsw,
		Events:   make(chan ChangeEvent, 100),
		Errors:   make(chan error, 10),
		slotDirs: make(map[string]string),
		done:     make(chan struct{}),
	}

	go w.run()
	return w, nil
}

// WatchSlot adds a slot's git directory to the watch list
func (w *Watcher) WatchSlot(slotName, slotPath string) error {
	// Watch .git directory for changes
	gitDir := filepath.Join(slotPath, ".git")
	if err := w.watcher.Add(gitDir); err != nil {
		return err
	}
	w.slotDirs[gitDir] = slotName

	// Also watch HEAD and index files specifically
	headFile := filepath.Join(gitDir, "HEAD")
	if err := w.watcher.Add(headFile); err == nil {
		w.slotDirs[headFile] = slotName
	}

	indexFile := filepath.Join(gitDir, "index")
	if err := w.watcher.Add(indexFile); err == nil {
		w.slotDirs[indexFile] = slotName
	}

	// Watch refs/heads for branch changes
	refsDir := filepath.Join(gitDir, "refs", "heads")
	if err := w.watcher.Add(refsDir); err == nil {
		w.slotDirs[refsDir] = slotName
	}

	return nil
}

// run processes file system events
func (w *Watcher) run() {
	// Debounce events - don't send more than one event per slot per 500ms
	lastEvent := make(map[string]time.Time)
	debounceInterval := 500 * time.Millisecond

	for {
		select {
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}

			// Find which slot this belongs to
			slotName := ""
			for dir, name := range w.slotDirs {
				if event.Name == dir || filepath.Dir(event.Name) == dir {
					slotName = name
					break
				}
			}

			if slotName == "" {
				continue
			}

			// Debounce
			if last, exists := lastEvent[slotName]; exists {
				if time.Since(last) < debounceInterval {
					continue
				}
			}
			lastEvent[slotName] = time.Now()

			// Send event
			select {
			case w.Events <- ChangeEvent{
				SlotName: slotName,
				Path:     event.Name,
				Time:     time.Now(),
			}:
			default:
				// Channel full, skip
			}

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			select {
			case w.Errors <- err:
			default:
			}

		case <-w.done:
			return
		}
	}
}

// Close stops the watcher
func (w *Watcher) Close() error {
	close(w.done)
	return w.watcher.Close()
}
