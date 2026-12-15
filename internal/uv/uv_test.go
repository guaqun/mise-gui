package uv

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func makeHealthyVenv(t *testing.T, projDir, pyVer string) string {
	t.Helper()
	fakeHome := filepath.Join(t.TempDir(), "py-home")
	if err := os.MkdirAll(fakeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	venvDir := filepath.Join(projDir, ".venv")
	pyPath := VenvPythonPath(venvDir)
	if err := os.MkdirAll(filepath.Dir(pyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pyPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "home = " + fakeHome + "\nversion = " + pyVer + "\ninclude-system-site-packages = false\n"
	if err := os.WriteFile(filepath.Join(venvDir, "pyvenv.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	sp := filepath.Join(venvDir, "lib", "python3.12", "site-packages", "requests-2.32.0.dist-info")
	if err := os.MkdirAll(sp, 0o755); err != nil {
		t.Fatal(err)
	}
	return venvDir
}

func TestInspectProjectAllFiveTypes(t *testing.T) {
	// 1. uv project (pyproject.toml + uv.lock)
	uvDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(uvDir, "pyproject.toml"), []byte("[project]\nrequires-python = \">=3.12\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(uvDir, "uv.lock"), []byte("version = 1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(uvDir, ".python-version"), []byte("3.12.8\n"), 0o644)
	makeHealthyVenv(t, uvDir, "3.12.8")

	gotUV := InspectProject(uvDir)
	if gotUV.Type != TypeUV || gotUV.RequiresPython != ">=3.12" || gotUV.PythonVersionFile != "3.12.8" {
		t.Errorf("uv project = %+v", gotUV)
	}
	if gotUV.Venv.Status != VenvHealthy || gotUV.Venv.PythonVersion != "3.12.8" || gotUV.Venv.DistInfoCount != 1 {
		t.Errorf("uv venv = %+v", gotUV.Venv)
	}

	// 2. pyproject without uv.lock
	pypDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(pypDir, "pyproject.toml"), []byte("[project]\nname = \"demo\"\n"), 0o644)
	gotPyp := InspectProject(pypDir)
	if gotPyp.Type != TypePyproject || gotPyp.Venv.Status != VenvMissing {
		t.Errorf("pyproject project = %+v", gotPyp)
	}

	// 3. requirements.txt only
	reqDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(reqDir, "requirements.txt"), []byte("flask==3.0.0\n"), 0o644)
	gotReq := InspectProject(reqDir)
	if gotReq.Type != TypeRequirements {
		t.Errorf("requirements project = %+v", gotReq)
	}

	// 4. venv-only (orphan .venv)
	venvOnlyDir := t.TempDir()
	makeHealthyVenv(t, venvOnlyDir, "3.11.9")
	gotVenvOnly := InspectProject(venvOnlyDir)
	if gotVenvOnly.Type != TypeVenvOnly || gotVenvOnly.Venv.Status != VenvHealthy {
		t.Errorf("venv-only project = %+v", gotVenvOnly)
	}

	// 5. none (non-Python directory)
	noneDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(noneDir, "README.md"), []byte("# hello\n"), 0o644)
	gotNone := InspectProject(noneDir)
	if gotNone.Type != TypeNone || gotNone.Venv.Status != VenvMissing {
		t.Errorf("none project = %+v", gotNone)
	}
}

func TestParsePyvenvCfg(t *testing.T) {
	normal := `
home = /Users/demo/.local/share/mise/installs/python/3.12.8/bin
include-system-site-packages = true
version = 3.12.8
`
	cfg := ParsePyvenvCfg(normal)
	if cfg.Home != "/Users/demo/.local/share/mise/installs/python/3.12.8/bin" || cfg.Version != "3.12.8" || !cfg.IncludeSystemSitePackages {
		t.Errorf("normal pyvenv.cfg = %+v", cfg)
	}

	// Missing fields + version_info fallback
	partial := "version_info = 3.13.1\n"
	cfg2 := ParsePyvenvCfg(partial)
	if cfg2.Home != "" || cfg2.Version != "3.13.1" || cfg2.IncludeSystemSitePackages {
		t.Errorf("partial pyvenv.cfg = %+v", cfg2)
	}

	// Windows path style
	win := "home = C:\\Users\\dev\\AppData\\Local\\mise\\installs\\python\\3.12.0\r\nversion = 3.12.0\r\n"
	cfg3 := ParsePyvenvCfg(win)
	if cfg3.Home != `C:\Users\dev\AppData\Local\mise\installs\python\3.12.0` || cfg3.Version != "3.12.0" {
		t.Errorf("windows pyvenv.cfg = %+v", cfg3)
	}
}

func TestBrokenVenvDetection(t *testing.T) {
	// Case 1: pyvenv.cfg home does not exist
	dir1 := t.TempDir()
	venv1 := filepath.Join(dir1, ".venv")
	py1 := VenvPythonPath(venv1)
	_ = os.MkdirAll(filepath.Dir(py1), 0o755)
	_ = os.WriteFile(py1, []byte("#!/bin/sh\n"), 0o755)
	_ = os.WriteFile(filepath.Join(venv1, "pyvenv.cfg"), []byte("home = /nonexistent/python/bin\nversion = 3.12.0\n"), 0o644)

	info1 := InspectProject(dir1)
	if info1.Venv.Status != VenvBroken || !strings.Contains(info1.Venv.BrokenReason, "基础 Python 目录不存在") {
		t.Errorf("missing home venv = %+v", info1.Venv)
	}

	// Case 2: interpreter is a broken symlink
	if runtime.GOOS != "windows" {
		dir2 := t.TempDir()
		fakeHome := t.TempDir()
		venv2 := filepath.Join(dir2, ".venv")
		py2 := VenvPythonPath(venv2)
		_ = os.MkdirAll(filepath.Dir(py2), 0o755)
		_ = os.WriteFile(filepath.Join(venv2, "pyvenv.cfg"), []byte("home = "+fakeHome+"\nversion = 3.12.0\n"), 0o644)
		if err := os.Symlink("/nonexistent/bin/python3.12", py2); err != nil {
			t.Skipf("symlink not supported: %v", err)
		}
		info2 := InspectProject(dir2)
		if info2.Venv.Status != VenvBroken || !strings.Contains(info2.Venv.BrokenReason, "解释器不存在或符号链接已断裂") {
			t.Errorf("broken symlink interpreter = %+v", info2.Venv)
		}
	}
}

func TestRemoveVenvDoesNotFollowSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink test on unix")
	}
	externalDir := t.TempDir()
	sentinel := filepath.Join(externalDir, "important.txt")
	if err := os.WriteFile(sentinel, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	projDir := t.TempDir()
	venvLink := filepath.Join(projDir, ".venv")
	if err := os.Symlink(externalDir, venvLink); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	if err := RemoveVenv(projDir); err != nil {
		t.Fatalf("RemoveVenv(symlink) error: %v", err)
	}

	// Symlink itself must be gone
	if _, err := os.Lstat(venvLink); !os.IsNotExist(err) {
		t.Fatalf("expected .venv symlink to be removed, err=%v", err)
	}
	// External target directory & its contents must remain completely intact!
	data, err := os.ReadFile(sentinel)
	if err != nil || string(data) != "keep-me" {
		t.Fatalf("external symlink target was damaged: err=%v, data=%q", err, string(data))
	}
}

func TestScanProjectsRules(t *testing.T) {
	root := t.TempDir()

	// Top-level uv project + nested requirements subproject (depth 1 -> 2)
	projA := filepath.Join(root, "proj-a")
	_ = os.MkdirAll(projA, 0o755)
	_ = os.WriteFile(filepath.Join(projA, "pyproject.toml"), []byte("[project]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(projA, "uv.lock"), []byte("version = 1\n"), 0o644)

	nested := filepath.Join(projA, "services", "worker")
	_ = os.MkdirAll(nested, 0o755)
	_ = os.WriteFile(filepath.Join(nested, "requirements.txt"), []byte("pydantic\n"), 0o644)

	// Project inside node_modules (MUST be skipped)
	nmProj := filepath.Join(root, "web", "node_modules", "fake-py")
	_ = os.MkdirAll(nmProj, 0o755)
	_ = os.WriteFile(filepath.Join(nmProj, "requirements.txt"), []byte("ignored\n"), 0o644)

	// Project inside .venv (MUST be skipped)
	insideVenv := filepath.Join(projA, ".venv", "lib", "sub")
	_ = os.MkdirAll(insideVenv, 0o755)
	_ = os.WriteFile(filepath.Join(insideVenv, "pyproject.toml"), []byte("ignored\n"), 0o644)

	// Project beyond depth limit (depth 5 > MaxDepth 4 -> MUST be skipped)
	tooDeep := filepath.Join(root, "d1", "d2", "d3", "d4", "d5")
	_ = os.MkdirAll(tooDeep, 0o755)
	_ = os.WriteFile(filepath.Join(tooDeep, "requirements.txt"), []byte("too-deep\n"), 0o644)

	// Symlinked directory pointing outside (MUST NOT be followed)
	if runtime.GOOS != "windows" {
		extProj := t.TempDir()
		_ = os.WriteFile(filepath.Join(extProj, "requirements.txt"), []byte("ext\n"), 0o644)
		_ = os.Symlink(extProj, filepath.Join(root, "linked-proj"))
	}

	res, err := ScanProjects(context.Background(), ScanOptions{
		Roots:      []string{root},
		MaxDepth:   4,
		MaxResults: 500,
	}, nil)
	if err != nil {
		t.Fatalf("ScanProjects error: %v", err)
	}

	var foundDirs []string
	for _, p := range res.Projects {
		foundDirs = append(foundDirs, p.Dir)
	}
	if !slices.Contains(foundDirs, projA) {
		t.Errorf("expected projA in scan results, got %v", foundDirs)
	}
	if !slices.Contains(foundDirs, nested) {
		t.Errorf("expected nested project in scan results, got %v", foundDirs)
	}
	if slices.Contains(foundDirs, nmProj) {
		t.Errorf("node_modules project should have been skipped")
	}
	if slices.Contains(foundDirs, insideVenv) {
		t.Errorf(".venv internal project should have been skipped")
	}
	if slices.Contains(foundDirs, tooDeep) {
		t.Errorf("depth-5 project should have been skipped")
	}
	if len(foundDirs) != 2 {
		t.Errorf("expected exactly 2 discovered projects, got %d: %v", len(foundDirs), foundDirs)
	}
}

func TestParsePipListJSON(t *testing.T) {
	raw := `[
		{"name": "requests", "version": "2.32.3"},
		{"name": "my-app", "version": "0.1.0", "editable_project_location": "/tmp/my-app"}
	]`
	pkgs, err := ParsePipListJSON(raw)
	if err != nil || len(pkgs) != 2 {
		t.Fatalf("ParsePipListJSON = (%+v, %v)", pkgs, err)
	}
	if pkgs[0].Name != "my-app" || pkgs[0].EditableLocation != "/tmp/my-app" {
		t.Errorf("expected sorted editable package first, got %+v", pkgs[0])
	}
	if pkgs[1].Name != "requests" || pkgs[1].EditableLocation != "" {
		t.Errorf("unexpected second package: %+v", pkgs[1])
	}

	empty, err := ParsePipListJSON("[]")
	if err != nil || len(empty) != 0 {
		t.Fatalf("ParsePipListJSON([]) = (%+v, %v)", empty, err)
	}
}

func TestBuildCleanEnvStripsPollution(t *testing.T) {
	base := []string{
		"HOME=/Users/demo",
		"PATH=/usr/bin:/bin",
		"VIRTUAL_ENV=/other/project/.venv",
		"CONDA_PREFIX=/opt/conda",
		"CONDA_DEFAULT_ENV=base",
		"PYTHONHOME=/bad/python",
		"PYTHONPATH=/bad/site",
		"UV_PROJECT_ENVIRONMENT=/other/.venv",
		"UV_PYTHON=3.9",
		"UV_PYTHON_PREFERENCE=only-managed",
		"UV_MANAGED_PYTHON=1",
		"UV_INDEX_URL=https://mirrors.example.com/simple",
		"UV_DEFAULT_INDEX=https://mirrors.example.com/simple",
	}
	clean := BuildCleanEnv(base)
	m := make(map[string]string, len(clean))
	for _, kv := range clean {
		eq := strings.IndexByte(kv, '=')
		m[strings.ToUpper(kv[:eq])] = kv[eq+1:]
	}
	for _, forbidden := range []string{
		"VIRTUAL_ENV", "CONDA_PREFIX", "CONDA_DEFAULT_ENV",
		"PYTHONHOME", "PYTHONPATH", "UV_PROJECT_ENVIRONMENT",
		"UV_PYTHON", "UV_PYTHON_PREFERENCE", "UV_MANAGED_PYTHON",
	} {
		if _, exists := m[forbidden]; exists {
			t.Errorf("expected %s to be stripped from uv env", forbidden)
		}
	}
	if m["UV_INDEX_URL"] != "https://mirrors.example.com/simple" || m["UV_DEFAULT_INDEX"] != "https://mirrors.example.com/simple" {
		t.Errorf("expected user mirror index env vars to be preserved, got %v", m)
	}
	if m["NO_COLOR"] != "1" || m["UV_NO_PROGRESS"] != "1" {
		t.Errorf("expected NO_COLOR=1 and UV_NO_PROGRESS=1, got %v", m)
	}
	if m["HOME"] != "/Users/demo" {
		t.Errorf("expected HOME to be preserved")
	}
}

func TestCommandArgsFlags(t *testing.T) {
	syncArgs := SyncArgs("/tmp/proj", false)
	if !slices.Contains(syncArgs, "--project") || !slices.Contains(syncArgs, "--no-managed-python") || !slices.Contains(syncArgs, "--no-python-downloads") {
		t.Errorf("SyncArgs missing required flags: %v", syncArgs)
	}
	if slices.Contains(syncArgs, "--locked") {
		t.Errorf("SyncArgs(locked=false) should not contain --locked")
	}

	lockedArgs := SyncArgs("/tmp/proj", true)
	if !slices.Contains(lockedArgs, "--locked") {
		t.Errorf("SyncArgs(locked=true) missing --locked: %v", lockedArgs)
	}

	venvArgs := CreateVenvArgs()
	if !slices.Contains(venvArgs, "--no-managed-python") || !slices.Contains(venvArgs, "--no-python-downloads") {
		t.Errorf("CreateVenvArgs missing required flags: %v", venvArgs)
	}

	reqArgs := PipInstallReqArgs("/tmp/proj/.venv/bin/python", "/tmp/proj/requirements.txt")
	if !slices.Contains(reqArgs, "--python") {
		t.Errorf("PipInstallReqArgs missing --python: %v", reqArgs)
	}
	if slices.Contains(reqArgs, "--system") || slices.Contains(reqArgs, "--break-system-packages") {
		t.Errorf("PipInstallReqArgs must NEVER pass --system or --break-system-packages: %v", reqArgs)
	}
}

func TestIsLockOutdatedError(t *testing.T) {
	if !IsLockOutdatedError("error: The lockfile at `uv.lock` needs to be updated, but `--check` was provided") {
		t.Errorf("expected true for lockfile needs to be updated")
	}
	if IsLockOutdatedError("error: Failed to parse pyproject.toml: expected `=`") {
		t.Errorf("syntax error must not be reported as lock outdated")
	}
	if IsLockOutdatedError("error: No interpreter found for Python 3.13") {
		t.Errorf("missing python must not be reported as lock outdated")
	}
}

func TestListPackagesAsyncWithFakeUV(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test on unix")
	}
	dir := t.TempDir()
	fakeUV := filepath.Join(dir, "uv")
	script := "#!/bin/sh\nsleep 0.05\necho '[{\"name\":\"demo-pkg\",\"version\":\"1.2.3\"}]'\n"
	if err := os.WriteFile(fakeUV, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &Client{Binary: fakeUV}
	pkgs, err := c.ListPackages(context.Background(), dir, "/tmp/.venv/bin/python")
	if err != nil {
		t.Fatalf("ListPackages failed: %v", err)
	}
	if len(pkgs) != 1 || pkgs[0].Name != "demo-pkg" || pkgs[0].Version != "1.2.3" {
		t.Fatalf("unexpected packages: %+v", pkgs)
	}
}
