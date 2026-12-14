package mise

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ValidateToolSpec ensures a tool name or tool@version spec cannot be misinterpreted as a CLI flag.
func ValidateToolSpec(spec string) error {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return fmt.Errorf("工具名称不能为空")
	}
	if strings.HasPrefix(spec, "-") {
		return fmt.Errorf("工具名称不能以 '-' 开头: %q", spec)
	}
	for _, r := range spec {
		if unicode.IsSpace(r) {
			return fmt.Errorf("工具名称不能包含空白字符: %q", spec)
		}
	}
	return nil
}

// CompareVersions compares two version strings naturally so "10.0.0" > "9.0.0".
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func CompareVersions(a, b string) int {
	pa := splitVersionParts(a)
	pb := splitVersionParts(b)
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		if errA == nil && errB == nil {
			if na < nb {
				return -1
			}
			if na > nb {
				return 1
			}
			continue
		}
		if c := strings.Compare(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	if len(pa) < len(pb) {
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	return 0
}

func splitVersionParts(v string) []string {
	var parts []string
	var cur strings.Builder
	lastDigit := false
	hasCur := false

	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
		hasCur = false
	}

	for _, r := range v {
		if r == '.' || r == '-' || r == '+' || r == '_' {
			flush()
			continue
		}
		isDigit := r >= '0' && r <= '9'
		if hasCur && isDigit != lastDigit {
			flush()
		}
		cur.WriteRune(r)
		lastDigit = isDigit
		hasCur = true
	}
	flush()
	return parts
}

// ListTools returns all installed and active tools grouped by tool name.
func (c *Client) ListTools(ctx context.Context, workDir string) ([]ToolGroup, error) {
	out, _, err := c.Run(ctx, workDir, "ls", "--json")
	if err != nil {
		return nil, err
	}
	payload := extractJSONPayload(out)
	if len(payload) == 0 {
		return nil, nil
	}

	var raw map[string][]ToolVersion
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("parse mise ls --json: %w", err)
	}

	groups := make([]ToolGroup, 0, len(raw))
	for name, vers := range raw {
		g := ToolGroup{
			Name:     name,
			Versions: make([]ToolVersion, len(vers)),
		}
		for i, v := range vers {
			v.Tool = name
			g.Versions[i] = v
			if v.Active {
				g.HasActive = true
				if g.ActiveVersion == "" {
					g.ActiveVersion = v.Version
					if v.Source != nil {
						g.ActiveSource = v.Source.Path
					}
				}
			}
			if !v.Installed {
				g.HasMissing = true
			}
		}
		// Sort versions: active first, then installed, then newest natural version descending.
		slices.SortFunc(g.Versions, func(a, b ToolVersion) int {
			if a.Active != b.Active {
				if a.Active {
					return -1
				}
				return 1
			}
			if a.Installed != b.Installed {
				if a.Installed {
					return -1
				}
				return 1
			}
			return CompareVersions(b.Version, a.Version)
		})
		groups = append(groups, g)
	}

	// Sort tool groups: active first, then alphabetically.
	slices.SortFunc(groups, func(a, b ToolGroup) int {
		if a.HasActive != b.HasActive {
			if a.HasActive {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return groups, nil
}

// ListOutdated returns a map of tool name -> OutdatedInfo.
func (c *Client) ListOutdated(ctx context.Context, workDir string) (map[string]OutdatedInfo, error) {
	out, _, err := c.Run(ctx, workDir, "outdated", "--json")
	if err != nil {
		return nil, err
	}
	payload := extractJSONPayload(out)
	if len(payload) == 0 || string(payload) == "{}" {
		return map[string]OutdatedInfo{}, nil
	}
	var res map[string]OutdatedInfo
	if err := json.Unmarshal(payload, &res); err != nil {
		return nil, fmt.Errorf("parse mise outdated --json: %w", err)
	}
	return res, nil
}

// ListRemoteVersions fetches available versions for a tool, newest first.
func (c *Client) ListRemoteVersions(ctx context.Context, workDir, tool string) ([]string, error) {
	tool = strings.TrimSpace(tool)
	if err := ValidateToolSpec(tool); err != nil {
		return nil, err
	}
	out, _, err := c.Run(ctx, workDir, "ls-remote", "--", tool)
	if err != nil {
		return nil, err
	}
	var vers []string
	for _, line := range strings.Split(out, "\n") {
		v := strings.TrimSpace(line)
		if v == "" || strings.HasPrefix(v, "[WARN]") {
			continue
		}
		vers = append(vers, v)
	}
	// mise ls-remote prints oldest -> newest; reverse so newest is at top.
	slices.Reverse(vers)
	return vers, nil
}

// ListRegistry returns all tools in mise's registry.
func (c *Client) ListRegistry(ctx context.Context, workDir string) ([]RegistryTool, error) {
	out, _, err := c.Run(ctx, workDir, "registry")
	if err != nil {
		return nil, err
	}
	var tools []RegistryTool
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[WARN]") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		backend := ""
		if len(fields) > 1 {
			backend = strings.Join(fields[1:], " ")
		}
		tools = append(tools, RegistryTool{
			Short:   fields[0],
			Backend: backend,
		})
	}
	return tools, nil
}

// Install installs a tool spec (e.g. "node@22" or "go@latest") with streaming output.
func (c *Client) Install(ctx context.Context, workDir, spec string, scope UseScope, onLine func(string)) (string, error) {
	spec = strings.TrimSpace(spec)
	if err := ValidateToolSpec(spec); err != nil {
		return "", err
	}
	var args []string
	switch scope {
	case ScopeGlobal:
		args = []string{"use", "--global", "--", spec}
	case ScopeLocal:
		args = []string{"use", "--", spec}
	default:
		args = []string{"install", "--", spec}
	}
	return c.RunStream(ctx, workDir, onLine, args...)
}

// Use activates a tool version globally or in the current project.
func (c *Client) Use(ctx context.Context, workDir, spec string, global bool, onLine func(string)) (string, error) {
	spec = strings.TrimSpace(spec)
	if err := ValidateToolSpec(spec); err != nil {
		return "", err
	}
	args := []string{"use"}
	if global {
		args = append(args, "--global")
	}
	args = append(args, "--", spec)
	return c.RunStream(ctx, workDir, onLine, args...)
}

// Uninstall removes an installed tool version (e.g. "node@20.11.0").
func (c *Client) Uninstall(ctx context.Context, workDir, spec string, onLine func(string)) (string, error) {
	spec = strings.TrimSpace(spec)
	if err := ValidateToolSpec(spec); err != nil {
		return "", err
	}
	return c.RunStream(ctx, workDir, onLine, "uninstall", "--", spec)
}

// Upgrade upgrades a specific tool, or all outdated tools when tool is empty.
func (c *Client) Upgrade(ctx context.Context, workDir, tool string, onLine func(string)) (string, error) {
	args := []string{"upgrade"}
	tool = strings.TrimSpace(tool)
	if tool != "" {
		if err := ValidateToolSpec(tool); err != nil {
			return "", err
		}
		args = append(args, "--", tool)
	}
	return c.RunStream(ctx, workDir, onLine, args...)
}
