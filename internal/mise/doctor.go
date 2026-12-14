package mise

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// ShadowedGroup aggregates shadowed-shim warning lines sharing the same shadowing directory.
type ShadowedGroup struct {
	Dir   string
	Items []string
}

// DoctorDir represents a mise directory entry from `mise doctor`.
type DoctorDir struct {
	Name string
	Path string
}

// DoctorReport holds structured and raw diagnostic output from `mise doctor`.
type DoctorReport struct {
	Version     string
	Activated   *bool
	ShimsOnPath *bool
	Dirs        []DoctorDir
	Problems    []string
	Warnings    []string
	RawOutput   string
	Healthy     bool
}

// Doctor runs `mise doctor` (trying --json first for structured data, plus plain output).
// Note: `mise doctor` exits with status 1 when problems are found, which is still a valid report.
func (c *Client) Doctor(ctx context.Context, workDir string) (DoctorReport, error) {
	// Run plain text doctor for human-readable full report.
	plainOut, plainCombined, plainErr := c.Run(ctx, workDir, "doctor")
	if errors.Is(plainErr, context.Canceled) {
		return DoctorReport{}, context.Canceled
	}
	rawText := strings.TrimSpace(plainOut)
	if rawText == "" {
		rawText = strings.TrimSpace(plainCombined)
	}

	// Run JSON doctor for structured fields.
	jsonOut, _, jsonErr := c.Run(ctx, workDir, "doctor", "--json")
	if errors.Is(jsonErr, context.Canceled) {
		return DoctorReport{}, context.Canceled
	}

	if report, ok := ParseDoctorJSON(jsonOut, rawText); ok {
		return report, nil
	}

	if rawText != "" {
		return ParseDoctorText(rawText, plainErr != nil), nil
	}
	if plainErr != nil {
		return DoctorReport{}, plainErr
	}
	return DoctorReport{Healthy: true}, nil
}

// ParseDoctorJSON parses `mise doctor --json` into a DoctorReport.
func ParseDoctorJSON(rawJSON, rawText string) (DoctorReport, bool) {
	payload := extractJSONPayload(rawJSON)
	if len(payload) == 0 || !json.Valid(payload) {
		return DoctorReport{}, false
	}

	var doc map[string]any
	if err := json.Unmarshal(payload, &doc); err != nil {
		return DoctorReport{}, false
	}

	rep := DoctorReport{
		RawOutput: rawText,
	}
	if rep.RawOutput == "" {
		if pretty, err := json.MarshalIndent(doc, "", "  "); err == nil {
			rep.RawOutput = string(pretty)
		}
	}

	if v, ok := doc["version"].(string); ok {
		rep.Version = v
	}
	if v, ok := doc["activated"].(bool); ok {
		rep.Activated = &v
	}
	if v, ok := doc["shims_on_path"].(bool); ok {
		rep.ShimsOnPath = &v
	}

	if dirsMap, ok := doc["dirs"].(map[string]any); ok {
		keys := make([]string, 0, len(dirsMap))
		for k := range dirsMap {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if p, ok := dirsMap[k].(string); ok && p != "" {
				rep.Dirs = append(rep.Dirs, DoctorDir{Name: k, Path: p})
			}
		}
	}

	rep.Problems = extractStringSlice(doc["problems"])
	rep.Warnings = extractStringSlice(doc["warnings"])
	rep.Healthy = len(rep.Problems) == 0 && len(rep.Warnings) == 0
	return rep, true
}

// ParseDoctorText extracts problems and warnings from plain-text `mise doctor` output.
func ParseDoctorText(rawText string, exitedNonZero bool) DoctorReport {
	rep := DoctorReport{
		RawOutput: rawText,
	}
	section := ""
	for _, rawLine := range strings.Split(rawText, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		low := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(low, "version:"):
			rep.Version = strings.TrimSpace(trimmed[len("version:"):])
			continue
		case low == "problems:" || strings.HasSuffix(low, "problems found:"):
			section = "problems"
			continue
		case low == "warnings:" || strings.HasSuffix(low, "warnings found:"):
			section = "warnings"
			continue
		case trimmed == "":
			section = ""
			continue
		}

		if section == "problems" {
			rep.Problems = append(rep.Problems, strings.TrimPrefix(trimmed, "• "))
		} else if section == "warnings" {
			rep.Warnings = append(rep.Warnings, strings.TrimPrefix(trimmed, "• "))
		} else if strings.Contains(low, "problem") && strings.Contains(low, "no problems found") {
			// Explicitly healthy marker
		} else if strings.HasPrefix(low, "error:") || strings.HasPrefix(low, "mise error") {
			rep.Problems = append(rep.Problems, trimmed)
		} else if strings.HasPrefix(low, "warn:") || strings.HasPrefix(low, "[warn]") || strings.HasPrefix(low, "mise warn") {
			rep.Warnings = append(rep.Warnings, trimmed)
		}
	}
	rep.Healthy = !exitedNonZero && len(rep.Problems) == 0 && len(rep.Warnings) == 0
	return rep
}

func extractStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// GroupDoctorWarnings groups shadowed-shim warning lines by the shadowing directory
// (e.g. "/opt/homebrew/bin", "/usr/bin") while preserving all other warnings verbatim.
// Shadow-block state is strictly scoped to each individual warning entry.
func GroupDoctorWarnings(warnings []string) ([]ShadowedGroup, []string) {
	byDir := make(map[string][]string)
	var dirOrder []string
	var others []string

	for _, w := range warnings {
		lines := strings.Split(w, "\n")
		blockShadow := strings.Contains(strings.ToLower(w), "shadowed")
		inShadowBlock := blockShadow

		var nonShadowLines []string
		for _, rawLine := range lines {
			line := strings.TrimSpace(rawLine)
			if line == "" {
				continue
			}
			low := strings.ToLower(line)
			if strings.Contains(low, "shims are shadowed") {
				inShadowBlock = true
				continue
			}
			if inShadowBlock || strings.Contains(low, "shadowed by") {
				if dir, ok := extractShadowDir(line); ok {
					if _, exists := byDir[dir]; !exists {
						dirOrder = append(dirOrder, dir)
					}
					byDir[dir] = append(byDir[dir], line)
					continue
				}
				if blockShadow && strings.HasPrefix(low, "this means") {
					continue
				}
			}
			nonShadowLines = append(nonShadowLines, line)
		}
		if len(nonShadowLines) > 0 {
			others = append(others, strings.Join(nonShadowLines, "\n"))
		}
	}

	groups := make([]ShadowedGroup, 0, len(dirOrder))
	for _, d := range dirOrder {
		groups = append(groups, ShadowedGroup{
			Dir:   d,
			Items: byDir[d],
		})
	}
	slices.SortFunc(groups, func(a, b ShadowedGroup) int {
		if len(a.Items) != len(b.Items) {
			if len(a.Items) > len(b.Items) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Dir, b.Dir)
	})
	return groups, others
}

// extractShadowDir extracts the parent directory of an executable path in a shadowed-shim line.
func extractShadowDir(line string) (string, bool) {
	fields := strings.Fields(line)
	for i := len(fields) - 1; i >= 0; i-- {
		tok := strings.Trim(fields[i], "()[]\"'`,;:")
		if strings.HasPrefix(tok, "/") && strings.Count(tok, "/") >= 2 {
			return filepath.Dir(tok), true
		}
		// Windows path e.g. C:\Program Files\...\foo.exe
		if len(tok) >= 4 && tok[1] == ':' && (tok[2] == '\\' || tok[2] == '/') {
			return filepath.Dir(tok), true
		}
	}
	return "", false
}
