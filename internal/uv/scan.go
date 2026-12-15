package uv

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	DefaultScanMaxDepth   = 4
	DefaultScanMaxResults = 500
)

// ScanOptions configures Python project discovery under one or more root directories.
type ScanOptions struct {
	Roots      []string
	MaxDepth   int
	MaxResults int
}

// ScanResult holds the discovered projects and whether the result cap was hit.
type ScanResult struct {
	Projects  []ProjectInfo
	Truncated bool
}

var skippedDirNames = map[string]bool{
	".git":          true,
	"node_modules":  true,
	".venv":         true,
	"site-packages": true,
	"__pycache__":   true,
	"dist":          true,
	"build":         true,
	"target":        true,
}

// ScanProjects walks roots up to MaxDepth (default 4) without following symlinked directories,
// skipping .git/node_modules/.venv/site-packages/__pycache__ and hidden directories.
// Discovered projects are streamed incrementally via onBatch and capped at MaxResults (default 500).
func ScanProjects(ctx context.Context, opts ScanOptions, onBatch func(batch []ProjectInfo)) (ScanResult, error) {
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = DefaultScanMaxDepth
	}
	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = DefaultScanMaxResults
	}

	var all []ProjectInfo
	var pendingBatch []ProjectInfo
	seenDirs := make(map[string]bool)
	truncated := false

	flush := func() {
		if len(pendingBatch) > 0 && onBatch != nil {
			cp := slices.Clone(pendingBatch)
			pendingBatch = pendingBatch[:0]
			onBatch(cp)
		}
	}

	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if truncated {
			return nil
		}
		clean := filepath.Clean(dir)
		if seenDirs[clean] {
			return nil
		}
		seenDirs[clean] = true

		info := InspectProject(clean)
		if info.Type != TypeNone {
			if len(all) >= maxResults {
				truncated = true
				return nil
			}
			all = append(all, info)
			pendingBatch = append(pendingBatch, info)
			if len(pendingBatch) >= 12 {
				flush()
			}
		}

		if depth >= maxDepth {
			return nil
		}

		entries, err := os.ReadDir(clean)
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if truncated {
				return nil
			}
			name := e.Name()
			// Skip hidden directories (including .git, .venv) and known non-project directories
			if strings.HasPrefix(name, ".") || skippedDirNames[name] {
				continue
			}
			// Never follow symlinked directories
			if e.Type()&os.ModeSymlink != 0 {
				continue
			}
			if !e.IsDir() {
				continue
			}
			if err := walk(filepath.Join(clean, name), depth+1); err != nil {
				return err
			}
		}
		return nil
	}

	for _, root := range opts.Roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		// Resolve explicitly configured scan root if it is a symlink, while still never following symlinks inside the tree.
		resolved := root
		if linfo, err := os.Lstat(root); err == nil && linfo.Mode()&os.ModeSymlink != 0 {
			if target, err := filepath.EvalSymlinks(root); err == nil && target != "" {
				resolved = target
			}
		}
		if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
			continue
		}
		if err := walk(resolved, 0); err != nil {
			flush()
			SortScannedProjects(all)
			return ScanResult{Projects: all, Truncated: truncated}, err
		}
	}

	flush()
	SortScannedProjects(all)
	return ScanResult{Projects: all, Truncated: truncated}, nil
}

// SortScannedProjects orders projects: broken > missing > healthy, then by EffectiveLastModified descending.
func SortScannedProjects(projects []ProjectInfo) {
	rank := func(s VenvStatus) int {
		switch s {
		case VenvBroken:
			return 0
		case VenvMissing:
			return 1
		default:
			return 2
		}
	}
	slices.SortFunc(projects, func(a, b ProjectInfo) int {
		ra, rb := rank(a.Venv.Status), rank(b.Venv.Status)
		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		ta, tb := a.EffectiveLastModified(), b.EffectiveLastModified()
		if !ta.Equal(tb) {
			if ta.After(tb) {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Dir), strings.ToLower(b.Dir))
	})
}
