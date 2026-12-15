package mise

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"misegui/internal/proxy"
)

// Client wraps invocations of the `mise` CLI in a given working directory.
type Client struct {
	Binary string
}

// NewClient creates a Client, resolving the mise executable from PATH or common install locations.
func NewClient() *Client {
	return &Client{Binary: FindBinary()}
}

// FindBinary locates the `mise` executable even when launched outside a login shell (e.g. Finder/.app).
func FindBinary() string {
	exeName := "mise"
	if runtime.GOOS == "windows" {
		exeName = "mise.exe"
	}
	if p, err := exec.LookPath(exeName); err == nil && p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		userProfile := os.Getenv("USERPROFILE")
		if userProfile == "" {
			userProfile = home
		}
		candidates = []string{
			filepath.Join(localAppData, "mise", "bin", "mise.exe"),
			filepath.Join(localAppData, "Microsoft", "WinGet", "Links", "mise.exe"),
			filepath.Join(userProfile, "scoop", "shims", "mise.exe"),
			filepath.Join(userProfile, ".cargo", "bin", "mise.exe"),
			filepath.Join(userProfile, ".local", "bin", "mise.exe"),
		}
	} else {
		candidates = []string{
			"/opt/homebrew/bin/mise",
			"/opt/homebrew/opt/mise/bin/mise",
			"/usr/local/bin/mise",
			filepath.Join(home, ".local", "bin", "mise"),
			filepath.Join(home, ".cargo", "bin", "mise"),
		}
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return exeName
}

// Run executes a mise subcommand in workDir and returns stdout, combined output, and error.
func (c *Client) Run(ctx context.Context, workDir string, args ...string) (string, string, error) {
	cmd := c.prepareCmd(ctx, workDir, args...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	outStr := stdout.String()
	errStr := stderr.String()
	combined := strings.TrimSpace(outStr)
	if strings.TrimSpace(errStr) != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += strings.TrimSpace(errStr)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return outStr, combined, context.Canceled
		}
		msg := strings.TrimSpace(errStr)
		if msg == "" {
			msg = strings.TrimSpace(outStr)
		}
		if msg == "" {
			msg = err.Error()
		}
		return outStr, combined, fmt.Errorf("mise %s: %s", strings.Join(args, " "), msg)
	}
	return outStr, combined, nil
}

// RunStream executes a mise subcommand and streams combined stdout/stderr lines via onLine.
// It reads with bufio.Reader (no max line limit, so io.Pipe can never stall) and splits on
// both '\n' and '\r' so download progress bars update live.
func (c *Client) RunStream(ctx context.Context, workDir string, onLine func(line string), args ...string) (string, error) {
	cmd := c.prepareCmd(ctx, workDir, args...)

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return "", fmt.Errorf("mise %s: %w", strings.Join(args, " "), err)
	}

	var buf strings.Builder
	doneRead := make(chan struct{})
	go func() {
		defer close(doneRead)
		reader := bufio.NewReaderSize(pr, 32*1024)
		var line strings.Builder
		flushLine := func(isCarriageReturn bool) {
			s := line.String()
			line.Reset()
			if s == "" {
				return
			}
			// Only append newline-terminated lines to full log buffer (keep \r progress for live status).
			if !isCarriageReturn {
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
				// Cap individual in-memory line buffer at 64KB while continuing to drain the pipe.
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
		return combined, fmt.Errorf("mise %s: %s", strings.Join(args, " "), msg)
	}
	return combined, nil
}

func (c *Client) prepareCmd(ctx context.Context, workDir string, args ...string) *exec.Cmd {
	bin := c.Binary
	if bin == "" {
		bin = FindBinary()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if workDir != "" {
		if st, err := os.Stat(workDir); err == nil && st.IsDir() {
			cmd.Dir = workDir
		}
	}
	cmd.Env = buildEnv()
	return cmd
}

// Version returns the installed mise version string.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, _, err := c.Run(ctx, "", "--version")
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "[WARN]") {
			continue
		}
		if len(line) > 0 && (line[0] >= '0' && line[0] <= '9') {
			return line, nil
		}
	}
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0]), nil
	}
	return "", errors.New("empty version output")
}

// Trust trusts the mise config file(s) in workDir.
func (c *Client) Trust(ctx context.Context, workDir string) (string, error) {
	_, combined, err := c.Run(ctx, workDir, "trust")
	return combined, err
}

// IsUntrustedError reports whether an error string indicates an untrusted mise config file.
func IsUntrustedError(errMsg string) bool {
	low := strings.ToLower(errMsg)
	return strings.Contains(low, "not trusted") || strings.Contains(low, "mise trust")
}

// defaultShimsDir returns the platform mise shims directory.
// Priority on Unix: MISE_DATA_DIR > XDG_DATA_HOME/mise > ~/.local/share/mise.
// On Windows: MISE_DATA_DIR > %LOCALAPPDATA%\mise.
func defaultShimsDir() string {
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

// existingShimsDir returns defaultShimsDir only if the directory actually exists on disk,
// avoiding adding a nonexistent directory to PATH that would mask real doctor warnings.
func existingShimsDir() string {
	dir := defaultShimsDir()
	if dir == "" {
		return ""
	}
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}

// buildPathEnv prepends shimsDir to the front of PATH (deduplicating any existing copy)
// and appends extraPaths at the end without reordering existing entries.
func buildPathEnv(curPath, shimsDir string, extraPaths []string) string {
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

	// 1. Prepend shimsDir so mise shims are not shadowed by /opt/homebrew/bin or /usr/bin.
	add(shimsDir)

	// 2. Preserve existing PATH entries in order (excluding any duplicate shimsDir).
	if curPath != "" {
		for _, p := range strings.Split(curPath, sep) {
			add(p)
		}
	}

	// 3. Append fallback tool paths (homebrew, /usr/local/bin, etc.) at the end.
	for _, ep := range extraPaths {
		add(ep)
	}

	return strings.Join(parts, sep)
}

// buildEnv ensures mise shims (when present on disk) are prepended to PATH, fallback bin dirs are appended, and ANSI colors are disabled.
func buildEnv() []string {
	env := os.Environ()
	home, _ := os.UserHomeDir()
	shimsDir := existingShimsDir()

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
	for _, kv := range env {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "NO_COLOR=") || strings.HasPrefix(upper, "CLICOLOR=") {
			continue
		}
		if strings.HasPrefix(upper, "PATH=") {
			hasPath = true
			eq := strings.IndexByte(kv, '=')
			out = append(out, kv[:eq+1]+buildPathEnv(kv[eq+1:], shimsDir, extraPaths))
			continue
		}
		out = append(out, kv)
	}
	if !hasPath {
		out = append(out, "PATH="+buildPathEnv("", shimsDir, extraPaths))
	}
	out = append(out, "NO_COLOR=1", "CLICOLOR=0", "MISE_YES=1")
	return proxy.ApplyToEnv(out, proxy.Current())
}

// extractJSONPayload trims any non-JSON prefix lines (e.g. "[WARN] ...") before parsing.
func extractJSONPayload(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if json.Valid([]byte(trimmed)) {
		return []byte(trimmed)
	}
	offset := 0
	for offset < len(trimmed) {
		ch := trimmed[offset]
		if (ch == '{' || ch == '[') && json.Valid([]byte(trimmed[offset:])) {
			return []byte(trimmed[offset:])
		}
		nl := strings.IndexByte(trimmed[offset:], '\n')
		if nl < 0 {
			break
		}
		offset += nl + 1
		for offset < len(trimmed) && (trimmed[offset] == ' ' || trimmed[offset] == '\t' || trimmed[offset] == '\r') {
			offset++
		}
	}
	return []byte(trimmed)
}
