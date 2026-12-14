package mise

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// GlobalConfigDir returns the platform-appropriate global mise config directory.
func GlobalConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("MISE_CONFIG_DIR")); v != "" {
		return filepath.Clean(v)
	}
	if runtime.GOOS == "windows" {
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			return filepath.Join(local, "mise")
		}
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "mise")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "mise")
}

// ListConfigs returns the config files loaded by mise for workDir.
func (c *Client) ListConfigs(ctx context.Context, workDir string) ([]ConfigFile, error) {
	out, _, err := c.Run(ctx, workDir, "config", "ls", "--json")
	if err != nil {
		return nil, err
	}
	payload := extractJSONPayload(out)
	if len(payload) == 0 {
		return nil, nil
	}

	var files []ConfigFile
	if err := json.Unmarshal(payload, &files); err != nil {
		return nil, fmt.Errorf("parse mise config ls --json: %w", err)
	}

	globalPrefix := GlobalConfigDir()
	for i := range files {
		clean := filepath.Clean(files[i].Path)
		files[i].Path = clean
		if isPathWithin(clean, globalPrefix) {
			files[i].IsGlobal = true
		}
	}
	return files, nil
}

// isPathWithin reports whether path equals dir or is a descendant inside dir.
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

// ReadConfigFile reads the raw text content of a config file.
func ReadConfigFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ValidateTOML performs lightweight syntax validation on a TOML file before saving.
// It catches common mistakes (unclosed section headers, unclosed strings/brackets, missing '=').
// TODO: Replace with a full TOML parser library or post-save `mise config ls` verification with rollback.
func ValidateTOML(content string) error {
	lines := strings.Split(content, "\n")
	bracketDepth := 0
	braceDepth := 0
	inTripleDouble := false
	inTripleSingle := false

	for idx, raw := range lines {
		lineNum := idx + 1
		line := strings.TrimSpace(raw)
		if line == "" || (!inTripleDouble && !inTripleSingle && strings.HasPrefix(line, "#")) {
			continue
		}

		// If not inside a multiline string/collection, validate top-level statement shape.
		if !inTripleDouble && !inTripleSingle && bracketDepth == 0 && braceDepth == 0 {
			if strings.HasPrefix(line, "[") {
				// Strip trailing comment outside brackets
				hdr := stripTOMLComment(line)
				if strings.HasPrefix(hdr, "[[") {
					if !strings.HasSuffix(hdr, "]]") || len(strings.TrimSpace(hdr[2:len(hdr)-2])) == 0 {
						return fmt.Errorf("第 %d 行: 表数组标题未闭合或为空", lineNum)
					}
				} else {
					if !strings.HasSuffix(hdr, "]") || len(strings.TrimSpace(hdr[1:len(hdr)-1])) == 0 {
						return fmt.Errorf("第 %d 行: Section 标题未闭合或为空", lineNum)
					}
				}
				continue
			}
			// Must be key = value
			eq := findUnquotedByte(line, '=')
			if eq < 0 {
				return fmt.Errorf("第 %d 行: 缺少 '=' 赋值符号", lineNum)
			}
			key := strings.TrimSpace(line[:eq])
			if key == "" {
				return fmt.Errorf("第 %d 行: 键名不能为空", lineNum)
			}
		}

		// Track quotes and brackets across the line.
		inDouble := false
		inSingle := false
		escaped := false
		for i := 0; i < len(line); i++ {
			ch := line[i]
			if inTripleDouble {
				if ch == '\\' && !escaped {
					escaped = true
					continue
				}
				if !escaped && strings.HasPrefix(line[i:], `"""`) {
					inTripleDouble = false
					i += 2
				}
				escaped = false
				continue
			}
			if inTripleSingle {
				if strings.HasPrefix(line[i:], `'''`) {
					inTripleSingle = false
					i += 2
				}
				continue
			}
			if inDouble {
				if ch == '\\' && !escaped {
					escaped = true
					continue
				}
				if ch == '"' && !escaped {
					inDouble = false
				}
				escaped = false
				continue
			}
			if inSingle {
				if ch == '\'' {
					inSingle = false
				}
				continue
			}

			if ch == '#' {
				break
			}
			if strings.HasPrefix(line[i:], `"""`) {
				inTripleDouble = true
				i += 2
				continue
			}
			if strings.HasPrefix(line[i:], `'''`) {
				inTripleSingle = true
				i += 2
				continue
			}
			switch ch {
			case '"':
				inDouble = true
			case '\'':
				inSingle = true
			case '[':
				bracketDepth++
			case ']':
				bracketDepth--
				if bracketDepth < 0 {
					return fmt.Errorf("第 %d 行: 多余的 ']'", lineNum)
				}
			case '{':
				braceDepth++
			case '}':
				braceDepth--
				if braceDepth < 0 {
					return fmt.Errorf("第 %d 行: 多余的 '}'", lineNum)
				}
			}
		}

		if inDouble || inSingle {
			return fmt.Errorf("第 %d 行: 字符串引号未闭合", lineNum)
		}
	}

	if inTripleDouble || inTripleSingle {
		return fmt.Errorf("多行字符串未闭合")
	}
	if bracketDepth != 0 {
		return fmt.Errorf("方括号 '[' 未闭合")
	}
	if braceDepth != 0 {
		return fmt.Errorf("花括号 '{' 未闭合")
	}
	return nil
}

func stripTOMLComment(s string) string {
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inDouble {
			if ch == '\\' && !escaped {
				escaped = true
				continue
			}
			if ch == '"' && !escaped {
				inDouble = false
			}
			escaped = false
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if ch == '"' {
			inDouble = true
		} else if ch == '\'' {
			inSingle = true
		} else if ch == '#' {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

func findUnquotedByte(s string, target byte) int {
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inDouble {
			if ch == '\\' && !escaped {
				escaped = true
				continue
			}
			if ch == '"' && !escaped {
				inDouble = false
			}
			escaped = false
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if ch == '"' {
			inDouble = true
		} else if ch == '\'' {
			inSingle = true
		} else if ch == '#' {
			return -1
		} else if ch == target {
			return i
		}
	}
	return -1
}

// SaveConfigFile atomically writes content to path while preserving symlinks and file permissions.
// If path is a symlink (e.g. managed via dotfiles), it resolves the target so the symlink is not broken.
// If path has a .toml extension, it validates TOML syntax before touching disk.
func SaveConfigFile(path, content string) error {
	if strings.EqualFold(filepath.Ext(path), ".toml") {
		if err := ValidateTOML(content); err != nil {
			return fmt.Errorf("TOML 语法校验失败: %w", err)
		}
	}

	targetPath := path
	if linfo, err := os.Lstat(path); err == nil && linfo.Mode()&os.ModeSymlink != 0 {
		if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != "" {
			targetPath = resolved
		}
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	perm := os.FileMode(0o644)
	if info, err := os.Stat(targetPath); err == nil {
		perm = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".mise-gui-*.tmp")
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

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// CreateProjectConfig creates a starter mise.toml in workDir if it doesn't already exist.
func CreateProjectConfig(workDir string) (string, error) {
	target := filepath.Join(workDir, "mise.toml")
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	starter := `# mise 项目配置文件
# 文档: https://mise.jdx.dev/configuration.html

[tools]
# node = "22"
# go = "latest"

[env]
# APP_ENV = "development"
`
	if err := SaveConfigFile(target, starter); err != nil {
		return "", err
	}
	return target, nil
}
