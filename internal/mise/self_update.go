package mise

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// InstallMethod identifies how the local `mise` binary was installed.
type InstallMethod string

const (
	InstallHomebrew InstallMethod = "Homebrew"
	InstallScript   InstallMethod = "官方脚本"
	InstallUnknown  InstallMethod = "未知"
)

// UpdateCheckStatus describes the result of checking for a newer mise release.
type UpdateCheckStatus string

const (
	UpdateUnchecked   UpdateCheckStatus = "unchecked"
	UpdateLatest      UpdateCheckStatus = "latest"
	UpdateAvailable   UpdateCheckStatus = "outdated"
	UpdateUnavailable UpdateCheckStatus = "unavailable"
)

// MiseSelfInfo holds version, installation method, and update check results for mise itself.
type MiseSelfInfo struct {
	RawVersion   string
	Current      string
	Latest       string
	Status       UpdateCheckStatus
	BinaryPath   string
	ResolvedPath string
	Method       InstallMethod
}

// DetectInstallMethod classifies how `mise` was installed based on its binary path and symlink target.
func DetectInstallMethod(binPath, resolvedPath, home, miseInstallPath string) InstallMethod {
	candidates := []string{binPath, resolvedPath}
	for _, raw := range candidates {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		norm := filepath.ToSlash(filepath.Clean(p))
		low := strings.ToLower(norm)
		if strings.HasPrefix(low, "/opt/homebrew/") ||
			strings.Contains(low, "/cellar/mise/") ||
			strings.Contains(low, "/homebrew/") {
			return InstallHomebrew
		}
	}

	cleanInstall := ""
	if strings.TrimSpace(miseInstallPath) != "" {
		cleanInstall = filepath.Clean(strings.TrimSpace(miseInstallPath))
	}
	localBin := ""
	if strings.TrimSpace(home) != "" {
		localBin = filepath.Join(filepath.Clean(home), ".local", "bin")
	}

	for _, raw := range candidates {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		if cleanInstall != "" && clean == cleanInstall {
			return InstallScript
		}
		if localBin != "" && isPathWithin(clean, localBin) {
			return InstallScript
		}
	}

	return InstallUnknown
}

// ExtractVersionToken extracts the leading version token (e.g. "2026.12.7") from a mise version line.
func ExtractVersionToken(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimPrefix(fields[0], "v")
}

// ParseVersionJSON parses `mise version --json` output into current version token, full raw version, and latest version.
// Missing or null `latest` is valid (e.g. offline or older mise) and returns latest="".
func ParseVersionJSON(raw string) (current, rawVersion, latest string, ok bool) {
	payload := extractJSONPayload(raw)
	if len(payload) == 0 || !json.Valid(payload) {
		return "", "", "", false
	}
	var doc struct {
		Version string  `json:"version"`
		Latest  *string `json:"latest"`
	}
	if err := json.Unmarshal(payload, &doc); err != nil {
		return "", "", "", false
	}
	rawVersion = strings.TrimSpace(doc.Version)
	current = ExtractVersionToken(rawVersion)
	if doc.Latest != nil {
		latest = ExtractVersionToken(*doc.Latest)
	}
	if current == "" {
		return "", "", "", false
	}
	return current, rawVersion, latest, true
}

// SelfUpdateCommand returns the binary, args, and human-readable command for upgrading mise itself.
// Returns supported=false for unknown installation methods so callers never guess.
func SelfUpdateCommand(method InstallMethod) (bin string, args []string, display string, supported bool) {
	switch method {
	case InstallHomebrew:
		return "brew", []string{"upgrade", "mise"}, "brew upgrade mise", true
	case InstallScript:
		return "mise", []string{"self-update", "--yes"}, "mise self-update --yes", true
	default:
		return "", nil, "", false
	}
}

// InspectSelf returns local binary path, symlink target, install method, and current version without network calls.
func (c *Client) InspectSelf(ctx context.Context) MiseSelfInfo {
	bin := c.Binary
	if bin == "" {
		bin = FindBinary()
	}
	resolved := ""
	if r, err := filepath.EvalSymlinks(bin); err == nil {
		resolved = r
	}
	home, _ := os.UserHomeDir()
	method := DetectInstallMethod(bin, resolved, home, os.Getenv("MISE_INSTALL_PATH"))

	rawVer, _ := c.Version(ctx)
	return MiseSelfInfo{
		RawVersion:   rawVer,
		Current:      ExtractVersionToken(rawVer),
		Status:       UpdateUnchecked,
		BinaryPath:   bin,
		ResolvedPath: resolved,
		Method:       method,
	}
}

// CheckMiseUpdate runs `mise version --json` to determine whether a newer mise release is available.
// Offline or older mise versions that omit `latest` return Status=UpdateUnavailable without error.
func (c *Client) CheckMiseUpdate(ctx context.Context, workDir string) (MiseSelfInfo, error) {
	info := c.InspectSelf(ctx)
	out, _, err := c.Run(ctx, workDir, "version", "--json")
	if errors.Is(err, context.Canceled) {
		return info, context.Canceled
	}
	if err != nil {
		info.Status = UpdateUnavailable
		return info, nil
	}
	cur, rawVer, latest, ok := ParseVersionJSON(out)
	if !ok {
		info.Status = UpdateUnavailable
		return info, nil
	}
	info.Current = cur
	info.RawVersion = rawVer
	info.Latest = latest
	if latest == "" {
		info.Status = UpdateUnavailable
		return info, nil
	}
	if CompareVersions(latest, cur) > 0 {
		info.Status = UpdateAvailable
	} else {
		info.Status = UpdateLatest
	}
	return info, nil
}

// UpgradeMiseSelf upgrades mise itself according to its detected installation method.
// Never invokes `mise self-update` for Homebrew installs.
func (c *Client) UpgradeMiseSelf(ctx context.Context, workDir string, method InstallMethod, onLine func(string)) (string, error) {
	bin, args, _, ok := SelfUpdateCommand(method)
	if !ok {
		return "", fmt.Errorf("未知的 mise 安装方式，无法自动升级，请参考官方文档手动升级")
	}
	if method == InstallScript {
		return c.RunStream(ctx, workDir, onLine, args...)
	}
	// Homebrew upgrade: resolve brew binary cleanly
	brewBin := findBrewBinary()
	if brewBin == "" {
		brewBin = bin
	}
	return runExternalStream(ctx, workDir, brewBin, onLine, args...)
}

func findBrewBinary() string {
	if p, err := exec.LookPath("brew"); err == nil && p != "" {
		return p
	}
	for _, cand := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

func runExternalStream(ctx context.Context, workDir, bin string, onLine func(string), args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if workDir != "" {
		if st, err := os.Stat(workDir); err == nil && st.IsDir() {
			cmd.Dir = workDir
		}
	}
	cmd.Env = buildEnv()

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return "", fmt.Errorf("%s %s: %w", bin, strings.Join(args, " "), err)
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
		return combined, fmt.Errorf("%s %s: %s", filepath.Base(bin), strings.Join(args, " "), msg)
	}
	return combined, nil
}

// ParseSelfUpdateAuto parses the output of `mise settings get self_update.auto`.
// Besides true/false, mise allows duration intervals such as "1d" or "12h", which count as enabled.
func ParseSelfUpdateAuto(raw string) (enabled bool, rawValue string) {
	trimmed := strings.TrimSpace(raw)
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
	low := strings.ToLower(trimmed)
	switch low {
	case "", "false", "0", "no", "off", "null", "none":
		return false, trimmed
	default:
		// "true", "1", or duration intervals like "1d", "12h", "7d" all mean auto-update is enabled.
		return true, trimmed
	}
}

// GetSelfUpdateAuto reads `mise settings get self_update.auto`.
func (c *Client) GetSelfUpdateAuto(ctx context.Context, workDir string) (bool, error) {
	out, _, err := c.Run(ctx, workDir, "settings", "get", "self_update.auto")
	if errors.Is(err, context.Canceled) {
		return false, context.Canceled
	}
	if err != nil {
		return false, nil
	}
	enabled, _ := ParseSelfUpdateAuto(out)
	return enabled, nil
}

// SetSelfUpdateAuto updates `self_update.auto` via `mise settings set self_update.auto true/false`.
func (c *Client) SetSelfUpdateAuto(ctx context.Context, workDir string, enabled bool, onLine func(string)) (string, error) {
	val := "false"
	if enabled {
		val = "true"
	}
	return c.RunStream(ctx, workDir, onLine, "settings", "set", "self_update.auto", val)
}
