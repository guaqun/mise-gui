package uv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Package represents an installed Python package from `uv pip list --format json`.
type Package struct {
	Name             string `json:"name"`
	Version          string `json:"version"`
	EditableLocation string `json:"editable_project_location"`
}

// ParsePipListJSON parses `uv pip list --format json` output into a sorted slice of Packages.
func ParsePipListJSON(raw string) ([]Package, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	// Trim any non-JSON prefix lines
	start := strings.IndexByte(trimmed, '[')
	if start >= 0 {
		trimmed = trimmed[start:]
	}
	var pkgs []Package
	if err := json.Unmarshal([]byte(trimmed), &pkgs); err != nil {
		return nil, fmt.Errorf("解析 uv pip list JSON 失败: %w", err)
	}
	slices.SortFunc(pkgs, func(a, b Package) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return pkgs, nil
}

// ListPackages runs `uv pip list --format json --python <pythonPath>`.
func (c *Client) ListPackages(ctx context.Context, projectDir, pythonPath string) ([]Package, error) {
	out, _, err := c.Run(ctx, projectDir, PipListArgs(pythonPath)...)
	if err != nil {
		return nil, err
	}
	return ParsePipListJSON(out)
}

// CheckDependencies runs `uv pip check --python <pythonPath>` and returns conflict lines (empty if healthy).
func (c *Client) CheckDependencies(ctx context.Context, projectDir, pythonPath string) ([]string, error) {
	out, combined, err := c.Run(ctx, projectDir, PipCheckArgs(pythonPath)...)
	if errors.Is(err, context.Canceled) {
		return nil, context.Canceled
	}
	if err == nil {
		return nil, nil
	}
	text := strings.TrimSpace(out)
	if text == "" {
		text = strings.TrimSpace(combined)
	}
	var issues []string
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(strings.ToLower(l), "checked ") {
			continue
		}
		issues = append(issues, l)
	}
	if len(issues) == 0 {
		issues = []string{err.Error()}
	}
	return issues, nil
}

// IsLockOutdatedError reports whether a `uv lock --check` error explicitly indicates an out-of-date lockfile
// (as opposed to missing uv, missing Python, syntax error, or network failure).
func IsLockOutdatedError(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "needs to be updated") ||
		strings.Contains(low, "out of date") ||
		strings.Contains(low, "out-of-date") ||
		strings.Contains(low, "unable to find lockfile") ||
		strings.Contains(low, "does not match") ||
		strings.Contains(low, "lockfile is not up to date")
}

// CheckLock runs `uv lock --check --project <dir>` (read-only) to test whether uv.lock is up to date.
// Only reports outdated=true when uv explicitly indicates lockfile staleness; other errors are returned in err.
func (c *Client) CheckLock(ctx context.Context, projectDir string) (outdated bool, detail string, err error) {
	_, combined, runErr := c.Run(ctx, projectDir, LockCheckArgs(projectDir)...)
	if errors.Is(runErr, context.Canceled) {
		return false, "", context.Canceled
	}
	if runErr == nil {
		return false, "", nil
	}
	trimmed := strings.TrimSpace(combined)
	if IsLockOutdatedError(trimmed + "\n" + runErr.Error()) {
		return true, trimmed, nil
	}
	return false, trimmed, runErr
}

// Sync runs `uv sync --project <dir> --no-managed-python --no-python-downloads [--locked]`.
func (c *Client) Sync(ctx context.Context, projectDir string, locked bool, onLine func(string)) (string, error) {
	return c.RunStream(ctx, projectDir, onLine, SyncArgs(projectDir, locked)...)
}

// CreateVenv removes any broken .venv first, then runs `uv venv --no-managed-python --no-python-downloads` inside projectDir.
func (c *Client) CreateVenv(ctx context.Context, projectDir string, onLine func(string)) (string, error) {
	info := InspectProject(projectDir)
	if info.Venv.Status == VenvBroken {
		if onLine != nil {
			onLine("检测到已失效的 .venv，正在清理后重建…")
		}
		if err := RemoveVenv(projectDir); err != nil {
			return "", err
		}
	}
	return c.RunStream(ctx, projectDir, onLine, CreateVenvArgs()...)
}

// InstallRequirements removes a broken .venv if present, creates .venv if missing, and runs `uv pip install -r requirements.txt`.
func (c *Client) InstallRequirements(ctx context.Context, projectDir string, onLine func(string)) (string, error) {
	var all strings.Builder
	info := InspectProject(projectDir)
	if info.Venv.Status != VenvHealthy {
		out, err := c.CreateVenv(ctx, projectDir, onLine)
		if out != "" {
			all.WriteString(out)
			all.WriteByte('\n')
		}
		if err != nil {
			return all.String(), err
		}
		info = InspectProject(projectDir)
	}
	reqFile := filepath.Join(filepath.Clean(projectDir), "requirements.txt")
	out, err := c.RunStream(ctx, projectDir, onLine, PipInstallReqArgs(info.Venv.PythonPath, reqFile)...)
	if out != "" {
		all.WriteString(out)
	}
	return strings.TrimSpace(all.String()), err
}

// RebuildVenv removes .venv safely and recreates/syncs according to project type in a single operation.
func (c *Client) RebuildVenv(ctx context.Context, projectDir string, projType ProjectType, onLine func(string)) (string, error) {
	if onLine != nil {
		onLine("正在删除旧的 .venv…")
	}
	if err := RemoveVenv(projectDir); err != nil {
		return "", err
	}
	switch projType {
	case TypeUV, TypePyproject:
		return c.Sync(ctx, projectDir, false, onLine)
	case TypeRequirements:
		return c.InstallRequirements(ctx, projectDir, onLine)
	default:
		return c.CreateVenv(ctx, projectDir, onLine)
	}
}

// IsMissingPythonError reports whether uv failed because the requested Python version is not available in PATH/mise.
func IsMissingPythonError(errMsg string) bool {
	low := strings.ToLower(errMsg)
	return strings.Contains(low, "no interpreter found") ||
		strings.Contains(low, "no python") ||
		strings.Contains(low, "managed python downloads are disabled") ||
		strings.Contains(low, "python downloads are disabled")
}
