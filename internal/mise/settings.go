package mise

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// GoSetGobinSetting represents the parsed state of `go.set_gobin`.
type GoSetGobinSetting struct {
	// Effective is the active boolean behavior (mise default is true when unset).
	Effective bool
	// Explicit is true when go.set_gobin is explicitly configured in mise settings.
	Explicit bool
	// RawValue is the trimmed output from `mise settings get go.set_gobin`.
	RawValue string
}

// GoBinPathStatus summarizes heuristic checks for ~/go/bin in user shell configs and mise env.
type GoBinPathStatus struct {
	TargetDir    string
	InMiseEnv    bool
	FoundConfigs []string
}

// GoToolComparison describes how an installs/go/*/bin binary compares to ~/go/bin.
type GoToolComparison string

const (
	GoToolMissingTarget GoToolComparison = "missing_target"
	GoToolSame          GoToolComparison = "same"
	GoToolTargetNewer   GoToolComparison = "target_newer"
	GoToolSourceNewer   GoToolComparison = "source_newer"
	GoToolDiffSameTime  GoToolComparison = "diff_same_time"
)

// MigratedGoTool describes a Go binary installed inside a mise-managed Go version's bin directory.
type MigratedGoTool struct {
	Name          string
	GoVersion     string
	SourcePath    string
	SourceSize    int64
	SourceModTime time.Time
	TargetPath    string
	TargetExists  bool
	TargetSize    int64
	TargetModTime time.Time
	Comparison    GoToolComparison
}

// CompareGoToolFiles compares source (installs) and target (~/go/bin) file metadata.
func CompareGoToolFiles(srcSize int64, srcMod time.Time, dstExists bool, dstSize int64, dstMod time.Time) GoToolComparison {
	if !dstExists {
		return GoToolMissingTarget
	}
	sSec := srcMod.Truncate(time.Second)
	dSec := dstMod.Truncate(time.Second)
	if srcSize == dstSize && sSec.Equal(dSec) {
		return GoToolSame
	}
	if dSec.After(sSec) {
		return GoToolTargetNewer
	}
	if sSec.After(dSec) {
		return GoToolSourceNewer
	}
	return GoToolDiffSameTime
}

// PartitionMigratedGoTools splits scanned tools into pending (missing in ~/go/bin) and existing (already in ~/go/bin).
func PartitionMigratedGoTools(tools []MigratedGoTool) (pending []MigratedGoTool, existing []MigratedGoTool) {
	for _, t := range tools {
		if t.TargetExists {
			existing = append(existing, t)
		} else {
			pending = append(pending, t)
		}
	}
	return pending, existing
}

// GoSetGobinArgs returns the exact `mise` CLI arguments to apply the chosen GOBIN strategy.
// When independentDir is true (recommended ~/go/bin), sets `go.set_gobin = false`.
// When independentDir is false (follow Go version / mise default), runs `unset` to keep config.toml clean.
func GoSetGobinArgs(independentDir bool) []string {
	if independentDir {
		return []string{"settings", "set", "go.set_gobin", "false"}
	}
	return []string{"settings", "unset", "go.set_gobin"}
}

// ParseGoSetGobin interprets the output of `mise settings get go.set_gobin` (plus optional explicit flag).
// Unset / empty / error falls back to mise default (Effective=true, Explicit=false).
func ParseGoSetGobin(rawOut string, cmdErr error, explicitlyConfigured bool) GoSetGobinSetting {
	trimmed := strings.TrimSpace(rawOut)
	// Strip any leading [WARN] lines if present
	if trimmed != "" {
		lines := strings.Split(trimmed, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			l := strings.TrimSpace(lines[i])
			if l != "" && !strings.HasPrefix(l, "[WARN]") {
				trimmed = l
				break
			}
		}
	}

	if cmdErr != nil || trimmed == "" || strings.EqualFold(trimmed, "null") || strings.EqualFold(trimmed, "none") {
		return GoSetGobinSetting{
			Effective: true,
			Explicit:  false,
			RawValue:  "",
		}
	}

	low := strings.ToLower(trimmed)
	switch low {
	case "false", "0", "no":
		return GoSetGobinSetting{
			Effective: false,
			Explicit:  true,
			RawValue:  "false",
		}
	case "true", "1", "yes":
		return GoSetGobinSetting{
			Effective: true,
			Explicit:  explicitlyConfigured,
			RawValue:  "true",
		}
	default:
		return GoSetGobinSetting{
			Effective: true,
			Explicit:  explicitlyConfigured,
			RawValue:  trimmed,
		}
	}
}

// GetGoSetGobin reads `go.set_gobin` via `mise settings get go.set_gobin` and checks `mise settings ls --json`
// to distinguish an explicit `true` from the implicit mise default.
func (c *Client) GetGoSetGobin(ctx context.Context, workDir string) (GoSetGobinSetting, error) {
	out, _, err := c.Run(ctx, workDir, "settings", "get", "go.set_gobin")
	if errors.Is(err, context.Canceled) {
		return GoSetGobinSetting{}, context.Canceled
	}

	explicit := false
	if lsOut, _, lsErr := c.Run(ctx, workDir, "settings", "ls", "--json"); lsErr == nil {
		explicit = hasExplicitSetting(lsOut, "go", "set_gobin")
	}

	return ParseGoSetGobin(out, err, explicit), nil
}

// hasExplicitSetting checks whether `mise settings ls --json` contains either `"go.set_gobin"` or nested `{"go": {"set_gobin": ...}}`.
func hasExplicitSetting(rawJSON, section, key string) bool {
	payload := extractJSONPayload(rawJSON)
	if len(payload) == 0 || !json.Valid(payload) {
		return false
	}
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		return false
	}
	if _, ok := m[section+"."+key]; ok {
		return true
	}
	if sub, ok := m[section].(map[string]any); ok {
		if _, ok := sub[key]; ok {
			return true
		}
	}
	return false
}

// SetGoSetGobin updates `go.set_gobin` using `mise settings set/unset` with streaming output.
func (c *Client) SetGoSetGobin(ctx context.Context, workDir string, independentDir bool, onLine func(string)) (string, error) {
	args := GoSetGobinArgs(independentDir)
	return c.RunStream(ctx, workDir, onLine, args...)
}

// UVVenvAutoSetting represents the state of `python.uv_venv_auto` in the current project.
type UVVenvAutoSetting struct {
	// Effective is the raw value (e.g. "false", "source", "create|source", "true").
	Effective string
	// Enabled reports whether auto-activation is active (not empty / "false").
	Enabled bool
	// Explicit reports whether `python.uv_venv_auto` is explicitly set in mise config.
	Explicit bool
}

// ParseUVVenvAuto interprets `mise settings get python.uv_venv_auto` output.
func ParseUVVenvAuto(rawOut string, cmdErr error, explicit bool) UVVenvAutoSetting {
	trimmed := strings.TrimSpace(rawOut)
	if trimmed != "" {
		lines := strings.Split(trimmed, "\n")
		for i := len(lines) - 1; i >= 0; i-- {
			l := strings.TrimSpace(lines[i])
			if l != "" && !strings.HasPrefix(l, "[WARN]") {
				trimmed = l
				break
			}
		}
	}
	if cmdErr != nil || trimmed == "" || strings.EqualFold(trimmed, "null") || strings.EqualFold(trimmed, "none") {
		return UVVenvAutoSetting{Effective: "false", Enabled: false, Explicit: false}
	}
	low := strings.ToLower(trimmed)
	enabled := low != "false" && low != "0" && low != "no"
	return UVVenvAutoSetting{
		Effective: trimmed,
		Enabled:   enabled,
		Explicit:  explicit,
	}
}

// GetUVVenvAuto reads `python.uv_venv_auto` in workDir and checks whether it is explicitly configured.
func (c *Client) GetUVVenvAuto(ctx context.Context, workDir string) (UVVenvAutoSetting, error) {
	out, _, err := c.Run(ctx, workDir, "settings", "get", "python.uv_venv_auto")
	if errors.Is(err, context.Canceled) {
		return UVVenvAutoSetting{}, context.Canceled
	}
	explicit := false
	if lsOut, _, lsErr := c.Run(ctx, workDir, "settings", "ls", "--json"); lsErr == nil {
		explicit = hasExplicitSetting(lsOut, "python", "uv_venv_auto")
	}
	return ParseUVVenvAuto(out, err, explicit), nil
}

// UVVenvAutoLocalArgs returns the exact mise CLI args to enable python.uv_venv_auto in project-local mise.toml.
func UVVenvAutoLocalArgs() []string {
	return []string{"settings", "set", "--local", "python.uv_venv_auto", "create|source"}
}

// SetUVVenvAutoLocal writes `python.uv_venv_auto = "create|source"` to the project-local mise.toml (--local).
func (c *Client) SetUVVenvAutoLocal(ctx context.Context, workDir string, onLine func(string)) (string, error) {
	return c.RunStream(ctx, workDir, onLine, UVVenvAutoLocalArgs()...)
}

// DefaultGoBinDir returns ~/go/bin (or $GOPATH/bin if GOPATH is explicitly set).
func DefaultGoBinDir() string {
	if gp := strings.TrimSpace(os.Getenv("GOPATH")); gp != "" {
		first := strings.Split(gp, string(os.PathListSeparator))[0]
		if first != "" {
			return filepath.Join(filepath.Clean(first), "bin")
		}
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, "go", "bin")
}

// MiseDataDir returns mise's data directory (MISE_DATA_DIR > XDG_DATA_HOME/mise > ~/.local/share/mise).
func MiseDataDir() string {
	if dataDir := strings.TrimSpace(os.Getenv("MISE_DATA_DIR")); dataDir != "" {
		return filepath.Clean(dataDir)
	}
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Join(localAppData, "mise")
		}
	} else if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
		return filepath.Join(filepath.Clean(xdgData), "mise")
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "mise")
}

// CheckGoBinInShell checks mise env PATH and common shell rc files for ~/go/bin references.
// Because a GUI process does not inherit interactive shell PATH, results are presented as hints, never false positives.
func CheckGoBinInShell(miseEnvVars []EnvVar) GoBinPathStatus {
	target := DefaultGoBinDir()
	status := GoBinPathStatus{TargetDir: target}

	// 1. Check mise env PATH
	for _, ev := range miseEnvVars {
		if strings.EqualFold(ev.Key, "PATH") {
			for _, entry := range strings.Split(ev.Value, string(os.PathListSeparator)) {
				if target != "" && filepath.Clean(entry) == filepath.Clean(target) {
					status.InMiseEnv = true
					break
				}
			}
			break
		}
	}

	// 2. Check common shell rc files for go/bin
	home, _ := os.UserHomeDir()
	if home == "" {
		return status
	}
	rcFiles := []string{
		filepath.Join(home, ".config", "fish", "config.fish"),
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".zprofile"),
		filepath.Join(home, ".bashrc"),
		filepath.Join(home, ".bash_profile"),
		filepath.Join(home, ".profile"),
	}
	for _, p := range rcFiles {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		text := string(data)
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.Contains(trimmed, "go/bin") || strings.Contains(trimmed, "GOPATH") {
				status.FoundConfigs = append(status.FoundConfigs, p)
				break
			}
		}
	}
	return status
}

// ScanMiseGoTools scans <miseDataDir>/installs/go/*/bin for user-installed Go binaries
// (excluding the Go toolchain binaries `go` and `gofmt`).
func ScanMiseGoTools(dataDir, targetGoBinDir string) []MigratedGoTool {
	if dataDir == "" {
		dataDir = MiseDataDir()
	}
	if targetGoBinDir == "" {
		targetGoBinDir = DefaultGoBinDir()
	}
	goInstallsDir := filepath.Join(dataDir, "installs", "go")
	verEntries, err := os.ReadDir(goInstallsDir)
	if err != nil {
		return nil
	}

	// Sort Go versions descending so if the same binary exists in multiple Go versions, newest wins.
	var versions []string
	for _, e := range verEntries {
		if e.IsDir() {
			versions = append(versions, e.Name())
		}
	}
	slices.SortFunc(versions, func(a, b string) int {
		return CompareVersions(b, a)
	})

	seenNames := make(map[string]bool)
	var tools []MigratedGoTool
	for _, ver := range versions {
		binDir := filepath.Join(goInstallsDir, ver, "bin")
		entries, err := os.ReadDir(binDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			low := strings.ToLower(name)
			if low == "go" || low == "gofmt" || low == "go.exe" || low == "gofmt.exe" {
				continue
			}
			if seenNames[name] {
				continue
			}
			srcPath := filepath.Join(binDir, name)
			info, err := os.Stat(srcPath)
			if err != nil || info.IsDir() {
				continue
			}
			// On Unix, require executable bit
			if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
				continue
			}
			seenNames[name] = true
			dstPath := filepath.Join(targetGoBinDir, name)
			dstInfo, dstErr := os.Stat(dstPath)
			dstExists := dstErr == nil && !dstInfo.IsDir()
			var dstSize int64
			var dstMod time.Time
			if dstExists {
				dstSize = dstInfo.Size()
				dstMod = dstInfo.ModTime()
			}
			tools = append(tools, MigratedGoTool{
				Name:          name,
				GoVersion:     ver,
				SourcePath:    srcPath,
				SourceSize:    info.Size(),
				SourceModTime: info.ModTime(),
				TargetPath:    dstPath,
				TargetExists:  dstExists,
				TargetSize:    dstSize,
				TargetModTime: dstMod,
				Comparison:    CompareGoToolFiles(info.Size(), info.ModTime(), dstExists, dstSize, dstMod),
			})
		}
	}
	slices.SortFunc(tools, func(a, b MigratedGoTool) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return tools
}

// CopyGoToolsToGoBin copies only pending Go binaries (missing in ~/go/bin) without overwriting existing files
// and without removing originals.
func CopyGoToolsToGoBin(tools []MigratedGoTool) (copied int, skipped int, err error) {
	if len(tools) == 0 {
		return 0, 0, nil
	}
	for _, t := range tools {
		if _, statErr := os.Stat(t.TargetPath); statErr == nil {
			skipped++
			continue
		}
		if mkErr := os.MkdirAll(filepath.Dir(t.TargetPath), 0o755); mkErr != nil {
			return copied, skipped, mkErr
		}
		if cpErr := copyExecutableAtomically(t.SourcePath, t.TargetPath); cpErr != nil {
			return copied, skipped, fmt.Errorf("复制 %s 失败: %w", t.Name, cpErr)
		}
		copied++
	}
	return copied, skipped, nil
}

// OverwriteSingleGoTool atomically copies one tool from installs to ~/go/bin, replacing the target
// without deleting the source file.
func OverwriteSingleGoTool(t MigratedGoTool) error {
	if err := os.MkdirAll(filepath.Dir(t.TargetPath), 0o755); err != nil {
		return err
	}
	if err := copyExecutableAtomically(t.SourcePath, t.TargetPath); err != nil {
		return fmt.Errorf("覆盖 %s 失败: %w", t.Name, err)
	}
	return nil
}

func copyExecutableAtomically(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o755
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".mise-go-migrate-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}
