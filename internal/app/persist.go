package app

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// PersistedState stores workspace, UI preferences, and window geometry across launches.
type PersistedState struct {
	WorkDir             string   `json:"work_dir"`
	RecentDirs          []string `json:"recent_dirs"`
	PythonScanRoots     []string `json:"python_scan_roots,omitempty"`
	LastPage            string   `json:"last_page,omitempty"`
	ThemeMode           string   `json:"theme_mode,omitempty"` // "system", "light", "dark"
	CheckUpdateOnLaunch bool     `json:"check_update_on_launch,omitempty"`
	ProxyMode           string   `json:"proxy_mode,omitempty"` // "system", "manual", "direct"
	ProxyURL            string   `json:"proxy_url,omitempty"`
	ProxyNoProxy        string   `json:"proxy_no_proxy,omitempty"`
	WindowWidth         int      `json:"window_width,omitempty"`
	WindowHeight        int      `json:"window_height,omitempty"`
	WindowX             int      `json:"window_x,omitempty"`
	WindowY             int      `json:"window_y,omitempty"`
	HasWindowPos        bool     `json:"has_window_pos,omitempty"`
}

func stateFilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "mise-gui", "state.json")
}

// LoadPersistedState reads saved state from Application Support (or returns zero value).
func LoadPersistedState() PersistedState {
	p := stateFilePath()
	if p == "" {
		return PersistedState{}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return PersistedState{}
	}
	var ps PersistedState
	if err := json.Unmarshal(data, &ps); err != nil {
		return PersistedState{}
	}
	return ps
}

func savePersistedState(ps PersistedState) {
	p := stateFilePath()
	if p == "" {
		return
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	// Tighten state.json to 0600 because proxy URL may contain credentials.
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	if err := os.Rename(tmpPath, p); err != nil {
		_ = os.Remove(tmpPath)
	}
}

const maxRecentDirs = 8

// updateRecentDirs prepends dir to prev, deduplicating any existing occurrence and capping at limit.
func updateRecentDirs(prev []string, dir string, limit int) []string {
	dir = filepath.Clean(dir)
	if dir == "" || dir == "." {
		return prev
	}
	if limit <= 0 {
		limit = maxRecentDirs
	}
	out := make([]string, 0, min(len(prev)+1, limit))
	out = append(out, dir)
	for _, p := range prev {
		clean := filepath.Clean(p)
		if clean == dir || clean == "" || clean == "." {
			continue
		}
		if len(out) >= limit {
			break
		}
		out = append(out, clean)
	}
	return out
}

// removeRecentDir returns a copy of prev without dir.
func removeRecentDir(prev []string, dir string) []string {
	target := filepath.Clean(dir)
	out := make([]string, 0, len(prev))
	for _, p := range prev {
		if filepath.Clean(p) != target {
			out = append(out, p)
		}
	}
	return out
}

// MiddleTruncatePath keeps both the prefix and tail of a long path, truncating the middle with "…".
func MiddleTruncatePath(p string, maxRunes int) string {
	runes := []rune(p)
	if maxRunes < 8 || len(runes) <= maxRunes {
		return p
	}
	head := (maxRunes - 1) / 2
	tail := maxRunes - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

func isValidDir(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
