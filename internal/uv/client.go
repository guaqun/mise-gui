package uv

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"misegui/internal/proxy"
)

// Client wraps invocations of the `uv` CLI with clean environment isolation.
type Client struct {
	mu     sync.RWMutex
	Binary string
}

// NewClient creates a uv Client, locating the uv executable from PATH, mise shims, or common install paths.
func NewClient() *Client {
	return &Client{Binary: FindUVBinary()}
}

// miseShimsDir returns mise's shims directory (mirrors internal/mise defaultShimsDir logic:
// MISE_DATA_DIR > XDG_DATA_HOME/mise > ~/.local/share/mise, Windows LOCALAPPDATA\mise\shims).
func miseShimsDir() string {
	if dataDir := strings.TrimSpace(os.Getenv("MISE_DATA_DIR")); dataDir != "" {
		return filepath.Join(filepath.Clean(dataDir), "shims")
	}
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Join(localAppData, "mise", "shims")
		}
	} else if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
		return filepath.Join(filepath.Clean(xdgData), "mise", "shims")
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "mise", "shims")
}

// FindUVBinary locates the `uv` executable even when launched from Finder without shell PATH.
// Search order: PATH -> mise shims -> ~/.local/bin -> /opt/homebrew/bin -> /usr/local/bin -> ~/.cargo/bin (Windows .exe equivalents).
func FindUVBinary() string {
	exeName := "uv"
	if runtime.GOOS == "windows" {
		exeName = "uv.exe"
	}
	if p, err := exec.LookPath(exeName); err == nil && p != "" {
		return p
	}

	home, _ := os.UserHomeDir()
	shims := miseShimsDir()
	var candidates []string
	if shims != "" {
		candidates = append(candidates, filepath.Join(shims, exeName))
	}
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		userProfile := os.Getenv("USERPROFILE")
		if userProfile == "" {
			userProfile = home
		}
		candidates = append(candidates,
			filepath.Join(userProfile, ".local", "bin", "uv.exe"),
			filepath.Join(localAppData, "uv", "uv.exe"),
			filepath.Join(localAppData, "Microsoft", "WinGet", "Links", "uv.exe"),
			filepath.Join(userProfile, ".cargo", "bin", "uv.exe"),
		)
	} else {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "uv"),
			"/opt/homebrew/bin/uv",
			"/usr/local/bin/uv",
			filepath.Join(home, ".cargo", "bin", "uv"),
		)
	}

	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

// strippedEnvKeys are Python/virtual-env/uv-interpreter variables that MUST be stripped
// before spawning uv so an activated terminal environment or UV_PYTHON override never
// pollutes another project's .venv or bypasses mise's Python selection.
// User index settings (UV_DEFAULT_INDEX, UV_INDEX_URL) are intentionally preserved.
var strippedEnvKeys = map[string]bool{
	"VIRTUAL_ENV":            true,
	"CONDA_PREFIX":           true,
	"CONDA_DEFAULT_ENV":      true,
	"PYTHONHOME":             true,
	"PYTHONPATH":             true,
	"UV_PROJECT_ENVIRONMENT": true,
	"UV_PYTHON":              true,
	"UV_PYTHON_PREFERENCE":   true,
	"UV_MANAGED_PYTHON":      true,
	"NO_COLOR":               true,
	"CLICOLOR":               true,
	"UV_NO_PROGRESS":         true,
}

// BuildCleanEnv constructs a clean environment slice from baseEnv:
// strips Python/venv pollution variables, prepends existing mise shims to PATH,
// appends fallback bin directories, and disables ANSI color & progress bars.
func BuildCleanEnv(baseEnv []string) []string {
	home, _ := os.UserHomeDir()
	shimsDir := ""
	if d := miseShimsDir(); d != "" {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			shimsDir = d
		}
	}

	var extraPaths []string
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		extraPaths = []string{
			filepath.Join(localAppData, "mise", "bin"),
			filepath.Join(home, ".local", "bin"),
		}
	} else {
		extraPaths = []string{
			"/opt/homebrew/bin",
			"/opt/homebrew/sbin",
			"/usr/local/bin",
			filepath.Join(home, ".local", "bin"),
		}
	}

	var out []string
	hasPath := false
	for _, kv := range baseEnv {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		keyUpper := strings.ToUpper(kv[:eq])
		if strippedEnvKeys[keyUpper] {
			continue
		}
		if keyUpper == "PATH" {
			hasPath = true
			out = append(out, kv[:eq+1]+buildPath(kv[eq+1:], shimsDir, extraPaths))
			continue
		}
		out = append(out, kv)
	}
	if !hasPath {
		out = append(out, "PATH="+buildPath("", shimsDir, extraPaths))
	}
	out = append(out, "NO_COLOR=1", "CLICOLOR=0", "UV_NO_PROGRESS=1")
	return proxy.ApplyToEnv(out, proxy.Current())
}

func buildPath(curPath, shimsDir string, extraPaths []string) string {
	sep := string(os.PathListSeparator)
	var parts []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		seen[clean] = true
		parts = append(parts, clean)
	}
	add(shimsDir)
	if curPath != "" {
		for _, p := range strings.Split(curPath, sep) {
			add(p)
		}
	}
	for _, ep := range extraPaths {
		add(ep)
	}
	return strings.Join(parts, sep)
}

// Pure argument constructors (enforcing --no-managed-python --no-python-downloads & explicit targets).

func SyncArgs(projectDir string, locked bool) []string {
	args := []string{"sync", "--project", filepath.Clean(projectDir), "--no-managed-python", "--no-python-downloads"}
	if locked {
		args = append(args, "--locked")
	}
	return args
}

func LockCheckArgs(projectDir string) []string {
	return []string{"lock", "--check", "--project", filepath.Clean(projectDir), "--no-managed-python", "--no-python-downloads"}
}

func CreateVenvArgs() []string {
	return []string{"venv", "--no-managed-python", "--no-python-downloads"}
}

func PipListArgs(pythonPath string) []string {
	return []string{"pip", "list", "--format", "json", "--python", filepath.Clean(pythonPath)}
}

func PipCheckArgs(pythonPath string) []string {
	return []string{"pip", "check", "--python", filepath.Clean(pythonPath)}
}

func PipInstallReqArgs(pythonPath, reqFile string) []string {
	return []string{"pip", "install", "-r", filepath.Clean(reqFile), "--python", filepath.Clean(pythonPath)}
}

// FormatCommand formats a uv invocation for logging.
func FormatCommand(args ...string) string {
	return "uv " + strings.Join(args, " ")
}

// GetBinary safely returns the currently resolved uv binary path.
func (c *Client) GetBinary() string {
	c.mu.RLock()
	b := c.Binary
	c.mu.RUnlock()
	return b
}

// Available reports whether a uv binary was found.
func (c *Client) Available() bool {
	if c.GetBinary() != "" {
		return true
	}
	return c.RefreshBinary() != ""
}

// RefreshBinary re-probes the uv binary path safely under lock.
func (c *Client) RefreshBinary() string {
	found := FindUVBinary()
	c.mu.Lock()
	c.Binary = found
	c.mu.Unlock()
	return found
}

func (c *Client) prepareCmd(ctx context.Context, workDir string, args ...string) (*exec.Cmd, error) {
	bin := c.GetBinary()
	if bin == "" {
		bin = c.RefreshBinary()
	}
	if bin == "" {
		return nil, errors.New("未找到 uv 可执行文件")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if workDir != "" {
		if st, err := os.Stat(workDir); err == nil && st.IsDir() {
			cmd.Dir = workDir
		}
	}
	cmd.Env = BuildCleanEnv(os.Environ())
	return cmd, nil
}

// Run executes uv and returns stdout, combined output, and error.
func (c *Client) Run(ctx context.Context, workDir string, args ...string) (string, string, error) {
	cmd, err := c.prepareCmd(ctx, workDir, args...)
	if err != nil {
		return "", "", err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	outStr := stdout.String()
	errStr := stderr.String()
	combined := strings.TrimSpace(outStr)
	if strings.TrimSpace(errStr) != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += strings.TrimSpace(errStr)
	}
	if runErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return outStr, combined, context.Canceled
		}
		msg := strings.TrimSpace(errStr)
		if msg == "" {
			msg = strings.TrimSpace(outStr)
		}
		if msg == "" {
			msg = runErr.Error()
		}
		return outStr, combined, fmt.Errorf("uv %s: %s", strings.Join(args, " "), msg)
	}
	return outStr, combined, nil
}

// RunStream executes uv and streams combined stdout/stderr lines split on '\n' and '\r'.
func (c *Client) RunStream(ctx context.Context, workDir string, onLine func(string), args ...string) (string, error) {
	cmd, err := c.prepareCmd(ctx, workDir, args...)
	if err != nil {
		return "", err
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return "", fmt.Errorf("uv %s: %w", strings.Join(args, " "), err)
	}

	var buf strings.Builder
	doneRead := make(chan struct{})
	go func() {
		defer close(doneRead)
		reader := bufio.NewReaderSize(pr, 32*1024)
		var line strings.Builder
		flushLine := func(isCR bool) {
			s := line.String()
			line.Reset()
			if s == "" {
				return
			}
			if !isCR {
				if buf.Len() > 0 {
					buf.WriteByte('\n')
				}
				buf.WriteString(s)
			}
			if onLine != nil {
				onLine(s)
			}
		}
		for {
			b, err := reader.ReadByte()
			if err != nil {
				if line.Len() > 0 {
					flushLine(false)
				}
				return
			}
			switch b {
			case '\n':
				flushLine(false)
			case '\r':
				flushLine(true)
			default:
				if line.Len() < 64*1024 {
					line.WriteByte(b)
				}
			}
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-doneRead
	_ = pr.Close()

	combined := strings.TrimSpace(buf.String())
	if waitErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return combined, context.Canceled
		}
		msg := combined
		if msg == "" {
			msg = waitErr.Error()
		}
		return combined, fmt.Errorf("uv %s: %s", strings.Join(args, " "), msg)
	}
	return combined, nil
}

// Version returns the installed `uv --version` string.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, _, err := c.Run(ctx, "", "--version")
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0]), nil
	}
	return "", errors.New("empty uv version output")
}

// RemoveVenv safely deletes <projectDir>/.venv.
// If .venv is a symlink, only the symlink itself is removed (never following into target).
func RemoveVenv(projectDir string) error {
	cleanProj := filepath.Clean(strings.TrimSpace(projectDir))
	if cleanProj == "" || cleanProj == "." || cleanProj == "/" {
		return fmt.Errorf("非法的项目目录: %q", projectDir)
	}
	target := filepath.Join(cleanProj, ".venv")
	if !isPathWithin(target, cleanProj) || filepath.Base(target) != ".venv" {
		return fmt.Errorf("安全校验失败，拒绝删除: %q", target)
	}
	linfo, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return os.Remove(target)
	}
	return os.RemoveAll(target)
}

func isPathWithin(path, dir string) bool {
	if dir == "" {
		return false
	}
	cleanDir := filepath.Clean(dir)
	cleanPath := filepath.Clean(path)
	if cleanPath == cleanDir {
		return true
	}
	return strings.HasPrefix(cleanPath, cleanDir+string(filepath.Separator))
}
