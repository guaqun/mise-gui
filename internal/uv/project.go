package uv

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ProjectType classifies a directory's Python project setup.
type ProjectType string

const (
	TypeUV           ProjectType = "uv"
	TypePyproject    ProjectType = "pyproject"
	TypeRequirements ProjectType = "requirements"
	TypeVenvOnly     ProjectType = "venv-only"
	TypeNone         ProjectType = "none"
)

// VenvStatus indicates the health of <dir>/.venv.
type VenvStatus string

const (
	VenvMissing VenvStatus = "missing"
	VenvHealthy VenvStatus = "healthy"
	VenvBroken  VenvStatus = "broken"
)

// PyvenvCfg holds fields parsed from .venv/pyvenv.cfg.
type PyvenvCfg struct {
	Home                      string
	Version                   string
	IncludeSystemSitePackages bool
}

// VenvInfo describes the .venv inside a project directory.
type VenvInfo struct {
	Path                      string
	Status                    VenvStatus
	BrokenReason              string
	PythonPath                string
	PythonVersion             string
	Home                      string
	IncludeSystemSitePackages bool
	DistInfoCount             int
	LastModified              time.Time
	IsSymlink                 bool
}

// ProjectInfo summarizes filesystem-level metadata for a Python project.
type ProjectInfo struct {
	Dir               string
	Name              string
	Type              ProjectType
	PythonVersionFile string
	RequiresPython    string
	PyprojectMtime    time.Time
	LockMtime         time.Time
	Venv              VenvInfo
	// LockOutdated is populated asynchronously by `uv lock --check` (not set by InspectProject).
	LockOutdated bool
}

// ParsePyvenvCfg parses key = value lines from a pyvenv.cfg file.
func ParsePyvenvCfg(content string) PyvenvCfg {
	var cfg PyvenvCfg
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		switch key {
		case "home":
			cfg.Home = val
		case "version", "version_info":
			if cfg.Version == "" || key == "version" {
				cfg.Version = val
			}
		case "include-system-site-packages":
			cfg.IncludeSystemSitePackages = strings.EqualFold(val, "true")
		}
	}
	return cfg
}

// VenvPythonPath returns the expected Python executable path inside venvDir.
func VenvPythonPath(venvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venvDir, "Scripts", "python.exe")
	}
	return filepath.Join(venvDir, "bin", "python")
}

// InspectProject inspects a directory purely via the filesystem (never runs uv).
func InspectProject(dir string) ProjectInfo {
	cleanDir := filepath.Clean(strings.TrimSpace(dir))
	info := ProjectInfo{
		Dir:  cleanDir,
		Name: filepath.Base(cleanDir),
		Type: TypeNone,
		Venv: VenvInfo{
			Path:   filepath.Join(cleanDir, ".venv"),
			Status: VenvMissing,
		},
	}

	pyprojectPath := filepath.Join(cleanDir, "pyproject.toml")
	uvLockPath := filepath.Join(cleanDir, "uv.lock")
	reqPath := filepath.Join(cleanDir, "requirements.txt")
	pyVerPath := filepath.Join(cleanDir, ".python-version")

	pyStat, hasPyproject := statRegular(pyprojectPath)
	lockStat, hasUVLock := statRegular(uvLockPath)
	_, hasReq := statRegular(reqPath)

	if hasPyproject {
		info.PyprojectMtime = pyStat.ModTime()
		info.RequiresPython = readRequiresPython(pyprojectPath)
	}
	if hasUVLock {
		info.LockMtime = lockStat.ModTime()
	}
	if data, err := os.ReadFile(pyVerPath); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
				info.PythonVersionFile = t
				break
			}
		}
	}

	info.Venv = inspectVenv(info.Venv.Path)
	hasVenv := info.Venv.Status != VenvMissing

	switch {
	case hasPyproject && hasUVLock:
		info.Type = TypeUV
	case hasPyproject:
		info.Type = TypePyproject
	case hasReq:
		info.Type = TypeRequirements
	case hasVenv:
		info.Type = TypeVenvOnly
	default:
		info.Type = TypeNone
	}

	return info
}

func inspectVenv(venvDir string) VenvInfo {
	v := VenvInfo{
		Path:       venvDir,
		Status:     VenvMissing,
		PythonPath: VenvPythonPath(venvDir),
	}

	linfo, err := os.Lstat(venvDir)
	if err != nil {
		return v
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		v.IsSymlink = true
	}
	st, err := os.Stat(venvDir)
	if err != nil || !st.IsDir() {
		v.Status = VenvBroken
		v.BrokenReason = ".venv 符号链接已失效或不是目录"
		return v
	}
	v.LastModified = st.ModTime()

	cfgPath := filepath.Join(venvDir, "pyvenv.cfg")
	cfgStat, cfgErr := os.Stat(cfgPath)
	if cfgErr == nil {
		if cfgStat.ModTime().After(v.LastModified) {
			v.LastModified = cfgStat.ModTime()
		}
		if data, err := os.ReadFile(cfgPath); err == nil {
			cfg := ParsePyvenvCfg(string(data))
			v.Home = cfg.Home
			v.PythonVersion = cfg.Version
			v.IncludeSystemSitePackages = cfg.IncludeSystemSitePackages
		}
	}

	// Count *.dist-info directories & check site-packages mtime
	sitePkgs := findSitePackagesDirs(venvDir)
	for _, sp := range sitePkgs {
		if spStat, err := os.Stat(sp); err == nil && spStat.ModTime().After(v.LastModified) {
			v.LastModified = spStat.ModTime()
		}
		if entries, err := os.ReadDir(sp); err == nil {
			for _, e := range entries {
				if e.IsDir() && strings.HasSuffix(e.Name(), ".dist-info") {
					v.DistInfoCount++
				}
			}
		}
	}

	// Health check: pyvenv.cfg home must exist (when present) and interpreter must exist (not broken symlink)
	if cfgErr != nil {
		v.Status = VenvBroken
		v.BrokenReason = "缺少 pyvenv.cfg"
		return v
	}
	if v.Home != "" {
		if hStat, err := os.Stat(v.Home); err != nil || !hStat.IsDir() {
			v.Status = VenvBroken
			v.BrokenReason = "基础 Python 目录不存在: " + v.Home
			return v
		}
	}
	pyPath := v.PythonPath
	if _, err := os.Stat(pyPath); err != nil {
		// Fallback check for python3 on Unix if python symlink is missing
		alt := filepath.Join(venvDir, "bin", "python3")
		if runtime.GOOS != "windows" {
			if _, altErr := os.Stat(alt); altErr == nil {
				v.PythonPath = alt
				v.Status = VenvHealthy
				return v
			}
		}
		v.Status = VenvBroken
		v.BrokenReason = "解释器不存在或符号链接已断裂: " + filepath.Base(pyPath)
		return v
	}

	v.Status = VenvHealthy
	return v
}

func findSitePackagesDirs(venvDir string) []string {
	var dirs []string
	// Windows layout: .venv/Lib/site-packages
	winSP := filepath.Join(venvDir, "Lib", "site-packages")
	if st, err := os.Stat(winSP); err == nil && st.IsDir() {
		dirs = append(dirs, winSP)
	}
	// Unix layout: .venv/lib/python3.*/site-packages
	libDir := filepath.Join(venvDir, "lib")
	if entries, err := os.ReadDir(libDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "python") {
				continue
			}
			sp := filepath.Join(libDir, e.Name(), "site-packages")
			if st, err := os.Stat(sp); err == nil && st.IsDir() {
				dirs = append(dirs, sp)
			}
		}
	}
	return dirs
}

// readRequiresPython performs a simple line scan of pyproject.toml for `requires-python = "..."`.
// Returns empty string if not found (never guesses).
func readRequiresPython(pyprojectPath string) string {
	data, err := os.ReadFile(pyprojectPath)
	if err != nil {
		return ""
	}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "requires-python") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		val := strings.TrimSpace(line[eq+1:])
		if idx := strings.IndexByte(val, '#'); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		val = strings.Trim(val, `"'`)
		if val != "" {
			return val
		}
	}
	return ""
}

func statRegular(p string) (os.FileInfo, bool) {
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return nil, false
	}
	return st, true
}

// CalculateVenvSize computes the logical disk size of venvDir lazily without following symlinks.
func CalculateVenvSize(ctx context.Context, venvDir string) (int64, error) {
	linfo, err := os.Lstat(venvDir)
	if err != nil {
		return 0, err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return linfo.Size(), nil
	}
	var total int64
	err = filepath.WalkDir(venvDir, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}

// EffectiveLastModified returns the most recent mtime among .venv, uv.lock, and pyproject.toml.
func (p ProjectInfo) EffectiveLastModified() time.Time {
	best := p.Venv.LastModified
	if p.LockMtime.After(best) {
		best = p.LockMtime
	}
	if p.PyprojectMtime.After(best) {
		best = p.PyprojectMtime
	}
	return best
}
