package slot

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manager manages all project slots
type Manager struct {
	Slots    []*Slot
	BasePath string // Base directory containing project checkouts
}

// NewManagerFromConfig creates a manager from explicit path mappings
func NewManagerFromConfig(pathMap map[string]string) *Manager {
	m := &Manager{
		Slots: make([]*Slot, 0, len(pathMap)),
	}

	// Sort names for consistent ordering
	names := make([]string, 0, len(pathMap))
	for name := range pathMap {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		path := pathMap[name]
		slot := NewSlot(name, path)
		if slot.Exists() && slot.HasGit() {
			m.Slots = append(m.Slots, slot)
		}
	}

	return m
}

// DetectSlots scans basePath for subdirectories that are git repositories
func DetectSlots(basePath string) *Manager {
	m := &Manager{
		BasePath: basePath,
		Slots:    make([]*Slot, 0),
	}

	entries, err := os.ReadDir(basePath)
	if err != nil {
		return m
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(basePath, name)
		sl := NewSlot(name, path)
		if sl.HasGit() {
			m.Slots = append(m.Slots, sl)
		}
	}

	return m
}

// GetSlot returns a slot by name
func (m *Manager) GetSlot(name string) *Slot {
	for _, s := range m.Slots {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// GetSlotByIndex returns a slot by index
func (m *Manager) GetSlotByIndex(idx int) *Slot {
	if idx < 0 || idx >= len(m.Slots) {
		return nil
	}
	return m.Slots[idx]
}

// FindCleanSlot returns the first slot with no uncommitted changes
func (m *Manager) FindCleanSlot() *Slot {
	for _, s := range m.Slots {
		if s.IsClean() {
			return s
		}
	}
	return nil
}

// FindAvailableSlot returns the first slot that is clean and not running
func (m *Manager) FindAvailableSlot() *Slot {
	for _, s := range m.Slots {
		if s.IsClean() && !s.IsRunning() {
			return s
		}
	}
	return nil
}

// Count returns the number of slots
func (m *Manager) Count() int {
	return len(m.Slots)
}

