package mise

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestExtractJSONPayload(t *testing.T) {
	raw := "[WARN] migrate: failed write\n{\"node\": [{\"version\": \"22.0.0\"}]}\n"
	got := string(extractJSONPayload(raw))
	want := "{\"node\": [{\"version\": \"22.0.0\"}]}"
	if got != want {
		t.Fatalf("extractJSONPayload() = %q, want %q", got, want)
	}

	arrRaw := "[WARN] notice\n[{\"path\": \"/tmp/mise.toml\"}]"
	gotArr := string(extractJSONPayload(arrRaw))
	wantArr := "[{\"path\": \"/tmp/mise.toml\"}]"
	if gotArr != wantArr {
		t.Fatalf("extractJSONPayload(array) = %q, want %q", gotArr, wantArr)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"10.0.0", "9.0.0", 1},
		{"9.0.0", "10.0.0", -1},
		{"1.27.4", "1.9.12", 1},
		{"temurin-21.0.13+2", "temurin-17.0.21+2", 1},
		{"temurin-25.0.5", "temurin-9.0.1", 1},
		{"22.14.0", "22.14.0", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateToolSpec(t *testing.T) {
	for _, ok := range []string{"node", "node@22.14.0", "aqua:BurntSushi/ripgrep@14.1.0", "java@temurin-21"} {
		if err := ValidateToolSpec(ok); err != nil {
			t.Errorf("ValidateToolSpec(%q) unexpected error: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "   ", "-g", "--global", "node 22"} {
		if err := ValidateToolSpec(bad); err == nil {
			t.Errorf("ValidateToolSpec(%q) expected error, got nil", bad)
		}
	}
}

func TestValidateTOMLAndAtomicSave(t *testing.T) {
	valid := `
# comment
[tools]
node = "22" # inline comment
python = ["3.12", "3.14"]

[env]
APP_ENV = 'development'
`
	if err := ValidateTOML(valid); err != nil {
		t.Fatalf("ValidateTOML(valid) error: %v", err)
	}

	invalids := []string{
		"[tools\nnode = \"22\"",
		"[tools]\nnode = \"22",
		"[tools]\ninvalid_line_without_equals",
	}
	for _, src := range invalids {
		if err := ValidateTOML(src); err == nil {
			t.Errorf("ValidateTOML(%q) expected error, got nil", src)
		}
	}

	// Verify atomic save preserves 0600 permissions and blocks bad TOML
	dir := t.TempDir()
	path := filepath.Join(dir, "mise.toml")
	if err := os.WriteFile(path, []byte("[tools]\ngo = \"1.27\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Invalid TOML must not overwrite existing file
	if err := SaveConfigFile(path, "[tools\nbroken"); err == nil {
		t.Fatalf("expected SaveConfigFile to reject invalid TOML")
	}
	afterBad, _ := os.ReadFile(path)
	if string(afterBad) != "[tools]\ngo = \"1.27\"\n" {
		t.Fatalf("existing file was modified on invalid TOML")
	}

	// Valid TOML must overwrite atomically and preserve 0600 permission
	if err := SaveConfigFile(path, valid); err != nil {
		t.Fatalf("SaveConfigFile(valid) error: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file perm = %o, want 0600", perm)
	}
}

func TestIsUntrustedError(t *testing.T) {
	if !IsUntrustedError("mise ERROR Config file /tmp/mise.toml is not trusted. Trust it with `mise trust`.") {
		t.Fatalf("expected IsUntrustedError to return true")
	}
	if IsUntrustedError("network timeout") {
		t.Fatalf("expected IsUntrustedError to return false")
	}
}

func TestSaveConfigFilePreservesSymlink(t *testing.T) {
	dir := t.TempDir()
	dotfilesDir := filepath.Join(dir, "dotfiles")
	configDir := filepath.Join(dir, "config", "mise")
	if err := os.MkdirAll(dotfilesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}

	realFile := filepath.Join(dotfilesDir, "config.toml")
	if err := os.WriteFile(realFile, []byte("[tools]\ngo = \"1.26\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(configDir, "config.toml")
	if err := os.Symlink(realFile, linkPath); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	updated := "[tools]\ngo = \"1.27\"\n"
	if err := SaveConfigFile(linkPath, updated); err != nil {
		t.Fatalf("SaveConfigFile(symlink) error: %v", err)
	}

	// Link must still be a symlink
	linfo, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatal(err)
	}
	if linfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected %s to remain a symlink after SaveConfigFile", linkPath)
	}

	// Real dotfiles target must have updated content and preserved 0600 perm
	got, err := os.ReadFile(realFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != updated {
		t.Fatalf("real target content = %q, want %q", string(got), updated)
	}
	rinfo, err := os.Stat(realFile)
	if err != nil {
		t.Fatal(err)
	}
	if perm := rinfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("real target perm = %o, want 0600", perm)
	}
}

func TestIsPathWithin(t *testing.T) {
	if !isPathWithin("/Users/a/.config/mise/config.toml", "/Users/a/.config/mise") {
		t.Fatalf("expected config.toml inside mise dir")
	}
	if isPathWithin("/Users/a/.config/mise2/config.toml", "/Users/a/.config/mise") {
		t.Fatalf("mise2 must not match mise prefix")
	}
}

func TestParseDoctorJSON(t *testing.T) {
	raw := `{
		"version": "2026.12.7 macos-arm64",
		"activated": true,
		"shims_on_path": false,
		"dirs": {"data": "/Users/a/.local/share/mise", "config": "/Users/a/.config/mise"},
		"problems": ["shim missing"],
		"warnings": ["old plugin"]
	}`
	rep, ok := ParseDoctorJSON(raw, "plain output")
	if !ok {
		t.Fatalf("ParseDoctorJSON returned ok=false")
	}
	if rep.Version != "2026.12.7 macos-arm64" {
		t.Errorf("Version = %q", rep.Version)
	}
	if rep.Activated == nil || !*rep.Activated {
		t.Errorf("expected Activated=true")
	}
	if rep.ShimsOnPath == nil || *rep.ShimsOnPath {
		t.Errorf("expected ShimsOnPath=false")
	}
	if len(rep.Dirs) != 2 || len(rep.Problems) != 1 || len(rep.Warnings) != 1 || rep.Healthy {
		t.Errorf("unexpected doctor report: %+v", rep)
	}
}

func TestBuildPathEnvPrependsShimsAndAppendsExtras(t *testing.T) {
	shims := "/Users/demo/.local/share/mise/shims"
	cur := "/usr/bin:/bin:/Users/demo/.local/share/mise/shims:/usr/sbin"
	extras := []string{"/opt/homebrew/bin", "/usr/local/bin"}

	got := buildPathEnv(cur, shims, extras)
	want := "/Users/demo/.local/share/mise/shims:/usr/bin:/bin:/usr/sbin:/opt/homebrew/bin:/usr/local/bin"
	if got != want {
		t.Fatalf("buildPathEnv() =\n  %q\nwant:\n  %q", got, want)
	}
}

func TestGroupDoctorWarnings(t *testing.T) {
	warnings := []string{
		"mise shims are shadowed by executables earlier in PATH:\n" +
			"  cmake is shadowed by /opt/homebrew/bin/cmake\n" +
			"  go is shadowed by /opt/homebrew/bin/go\n" +
			"  java is shadowed by /usr/bin/java\n" +
			"  javac is shadowed by /usr/bin/javac\n" +
			"  javadoc is shadowed by /usr/bin/javadoc",
		"some other unrelated warning",
	}

	groups, others := GroupDoctorWarnings(warnings)
	if len(groups) != 2 {
		t.Fatalf("expected 2 shadow groups, got %d: %+v", len(groups), groups)
	}
	if groups[0].Dir != "/usr/bin" || len(groups[0].Items) != 3 {
		t.Errorf("group[0] = %+v, want /usr/bin with 3 items", groups[0])
	}
	if groups[1].Dir != "/opt/homebrew/bin" || len(groups[1].Items) != 2 {
		t.Errorf("group[1] = %+v, want /opt/homebrew/bin with 2 items", groups[1])
	}
	if len(others) != 1 || others[0] != "some other unrelated warning" {
		t.Errorf("others = %+v, want [some other unrelated warning]", others)
	}
}

func TestGroupDoctorWarningsIsolatesAcrossEntries(t *testing.T) {
	warnings := []string{
		"mise shims are shadowed by executables earlier in PATH:\n  go is shadowed by /opt/homebrew/bin/go",
		"config file at /Users/demo/.config/mise/config.toml has deprecated key",
	}
	groups, others := GroupDoctorWarnings(warnings)
	if len(groups) != 1 || groups[0].Dir != "/opt/homebrew/bin" || len(groups[0].Items) != 1 {
		t.Fatalf("unexpected shadow groups: %+v", groups)
	}
	if len(others) != 1 || others[0] != "config file at /Users/demo/.config/mise/config.toml has deprecated key" {
		t.Fatalf("expected second warning with path to stay in others, got: %+v", others)
	}
}

func TestDefaultShimsDirPriority(t *testing.T) {
	// 1. MISE_DATA_DIR wins over XDG_DATA_HOME and default
	t.Setenv("MISE_DATA_DIR", "/custom/mise-data")
	t.Setenv("XDG_DATA_HOME", "/custom/xdg-data")
	if got := defaultShimsDir(); got != filepath.Join("/custom/mise-data", "shims") {
		t.Errorf("MISE_DATA_DIR priority: got %q", got)
	}

	// 2. XDG_DATA_HOME/mise/shims wins when MISE_DATA_DIR is empty
	t.Setenv("MISE_DATA_DIR", "")
	t.Setenv("XDG_DATA_HOME", "/custom/xdg-data")
	if got := defaultShimsDir(); got != filepath.Join("/custom/xdg-data", "mise", "shims") {
		t.Errorf("XDG_DATA_HOME priority: got %q", got)
	}

	// 3. Fallback to ~/.local/share/mise/shims when both are empty
	t.Setenv("MISE_DATA_DIR", "")
	t.Setenv("XDG_DATA_HOME", "")
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".local", "share", "mise", "shims")
	if got := defaultShimsDir(); got != want {
		t.Errorf("default fallback: got %q, want %q", got, want)
	}
}

func TestExistingShimsDirSkipsMissing(t *testing.T) {
	missingRoot := filepath.Join(t.TempDir(), "does-not-exist")
	t.Setenv("MISE_DATA_DIR", missingRoot)
	if got := existingShimsDir(); got != "" {
		t.Fatalf("expected empty string when shims dir does not exist, got %q", got)
	}

	existingRoot := t.TempDir()
	shimsPath := filepath.Join(existingRoot, "shims")
	if err := os.MkdirAll(shimsPath, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISE_DATA_DIR", existingRoot)
	if got := existingShimsDir(); got != shimsPath {
		t.Fatalf("expected %q when shims dir exists, got %q", shimsPath, got)
	}
}

func TestGoSetGobinArgsAndParse(t *testing.T) {
	if got := GoSetGobinArgs(true); !slices.Equal(got, []string{"settings", "set", "go.set_gobin", "false"}) {
		t.Errorf("GoSetGobinArgs(true) = %v", got)
	}
	if got := GoSetGobinArgs(false); !slices.Equal(got, []string{"settings", "unset", "go.set_gobin"}) {
		t.Errorf("GoSetGobinArgs(false) = %v", got)
	}

	// Unset / error -> mise default (Effective=true, Explicit=false)
	sUnset := ParseGoSetGobin("", errors.New("not set"), false)
	if !sUnset.Effective || sUnset.Explicit {
		t.Errorf("unset case = %+v, want Effective=true Explicit=false", sUnset)
	}

	// Explicit false -> independent ~/go/bin
	sFalse := ParseGoSetGobin("[WARN] minor\nfalse\n", nil, true)
	if sFalse.Effective || !sFalse.Explicit || sFalse.RawValue != "false" {
		t.Errorf("false case = %+v, want Effective=false Explicit=true", sFalse)
	}

	// Effective true, not explicitly configured -> mise default
	sDefaultTrue := ParseGoSetGobin("true\n", nil, false)
	if !sDefaultTrue.Effective || sDefaultTrue.Explicit {
		t.Errorf("default true case = %+v, want Effective=true Explicit=false", sDefaultTrue)
	}

	// Explicit true
	sExplicitTrue := ParseGoSetGobin("true\n", nil, true)
	if !sExplicitTrue.Effective || !sExplicitTrue.Explicit {
		t.Errorf("explicit true case = %+v, want Effective=true Explicit=true", sExplicitTrue)
	}

	// Explicit detection in `mise settings ls --json`
	if !hasExplicitSetting(`{"go":{"set_gobin":false}}`, "go", "set_gobin") {
		t.Errorf("expected nested go.set_gobin to be detected")
	}
	if !hasExplicitSetting(`{"go.set_gobin":true}`, "go", "set_gobin") {
		t.Errorf("expected flat go.set_gobin to be detected")
	}
	if hasExplicitSetting(`{"experimental":true}`, "go", "set_gobin") {
		t.Errorf("did not expect go.set_gobin to be detected")
	}
}

func TestScanAndCopyMiseGoTools(t *testing.T) {
	dataDir := t.TempDir()
	goBinDir := t.TempDir()
	verBin := filepath.Join(dataDir, "installs", "go", "1.27.4", "bin")
	if err := os.MkdirAll(verBin, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create toolchain binaries (must be ignored) and user tools (must be detected)
	for _, name := range []string{"go", "gofmt", "sqlc", "templ"} {
		if err := os.WriteFile(filepath.Join(verBin, name), []byte("bin-"+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Pre-create sqlc in ~/go/bin with a newer mtime to test TargetNewer & skipped-by-default
	sqlcDst := filepath.Join(goBinDir, "sqlc")
	if err := os.WriteFile(sqlcDst, []byte("newer-sqlc-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-1 * time.Minute)
	_ = os.Chtimes(filepath.Join(verBin, "sqlc"), older, older)
	_ = os.Chtimes(sqlcDst, newer, newer)

	tools := ScanMiseGoTools(dataDir, goBinDir)
	if len(tools) != 2 {
		t.Fatalf("expected 2 tools (sqlc, templ), got %d: %+v", len(tools), tools)
	}

	pending, existing := PartitionMigratedGoTools(tools)
	if len(pending) != 1 || pending[0].Name != "templ" || pending[0].Comparison != GoToolMissingTarget {
		t.Fatalf("pending = %+v, want [templ]", pending)
	}
	if len(existing) != 1 || existing[0].Name != "sqlc" || existing[0].Comparison != GoToolTargetNewer {
		t.Fatalf("existing = %+v, want [sqlc TargetNewer]", existing)
	}

	// CompareGoToolFiles unit cases
	if c := CompareGoToolFiles(100, older, true, 100, older); c != GoToolSame {
		t.Errorf("same file comparison = %q, want %q", c, GoToolSame)
	}
	if c := CompareGoToolFiles(100, newer, true, 200, older); c != GoToolSourceNewer {
		t.Errorf("source newer comparison = %q, want %q", c, GoToolSourceNewer)
	}

	// Batch CopyGoToolsToGoBin copies ONLY pending (templ) and skips existing (sqlc)
	copied, skipped, err := CopyGoToolsToGoBin(tools)
	if err != nil || copied != 1 || skipped != 1 {
		t.Fatalf("CopyGoToolsToGoBin = (%d, %d, %v), want (1, 1, nil)", copied, skipped, err)
	}
	sqlcData, _ := os.ReadFile(sqlcDst)
	if string(sqlcData) != "newer-sqlc-binary" {
		t.Errorf("sqlc was unexpectedly overwritten by batch copy")
	}
	templData, _ := os.ReadFile(filepath.Join(goBinDir, "templ"))
	if string(templData) != "bin-templ" {
		t.Errorf("templ content = %q, want bin-templ", string(templData))
	}
	// Originals must remain intact
	if _, err := os.Stat(filepath.Join(verBin, "templ")); err != nil {
		t.Errorf("original templ was removed: %v", err)
	}

	// Explicit single-tool overwrite replaces sqlc without deleting source
	if err := OverwriteSingleGoTool(existing[0]); err != nil {
		t.Fatalf("OverwriteSingleGoTool error: %v", err)
	}
	sqlcData, _ = os.ReadFile(sqlcDst)
	if string(sqlcData) != "bin-sqlc" {
		t.Errorf("sqlc content after single overwrite = %q, want bin-sqlc", string(sqlcData))
	}
	if _, err := os.Stat(filepath.Join(verBin, "sqlc")); err != nil {
		t.Errorf("original sqlc was removed after overwrite: %v", err)
	}
}

func TestDetectInstallMethod(t *testing.T) {
	home := "/Users/demo"
	cases := []struct {
		name, bin, resolved, installPath string
		want                             InstallMethod
	}{
		{"homebrew opt", "/opt/homebrew/bin/mise", "/opt/homebrew/Cellar/mise/2026.12.7/bin/mise", "", InstallHomebrew},
		{"homebrew intel cellar", "/usr/local/bin/mise", "/usr/local/Cellar/mise/2026.12.7/bin/mise", "", InstallHomebrew},
		{"official local bin", "/Users/demo/.local/bin/mise", "/Users/demo/.local/bin/mise", "", InstallScript},
		{"official custom MISE_INSTALL_PATH", "/custom/tools/mise", "", "/custom/tools/mise", InstallScript},
		{"unknown system path", "/usr/bin/mise", "/usr/bin/mise", "", InstallUnknown},
	}
	for _, tc := range cases {
		if got := DetectInstallMethod(tc.bin, tc.resolved, home, tc.installPath); got != tc.want {
			t.Errorf("%s: DetectInstallMethod = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseVersionJSONAndSelfUpdateCommand(t *testing.T) {
	// Normal output with [WARN] prefix and newer latest
	raw := `[WARN] migrate: failed write
{
  "version": "2026.12.7 macos-arm64 (2026-12-12)",
  "latest": "2026.12.9",
  "os": "macos",
  "arch": "arm64"
}`
	cur, full, latest, ok := ParseVersionJSON(raw)
	if !ok || cur != "2026.12.7" || latest != "2026.12.9" || full == "" {
		t.Fatalf("ParseVersionJSON(normal) = (%q, %q, %q, %v)", cur, full, latest, ok)
	}
	if CompareVersions(latest, cur) <= 0 {
		t.Errorf("expected %s > %s", latest, cur)
	}

	// Missing latest field (offline or older mise)
	cur2, _, latest2, ok2 := ParseVersionJSON(`{"version": "2026.12.7 macos-arm64"}`)
	if !ok2 || cur2 != "2026.12.7" || latest2 != "" {
		t.Fatalf("ParseVersionJSON(missing latest) = (%q, %q, %v)", cur2, latest2, ok2)
	}

	// Null latest field
	cur3, _, latest3, ok3 := ParseVersionJSON(`{"version": "2026.12.7", "latest": null}`)
	if !ok3 || cur3 != "2026.12.7" || latest3 != "" {
		t.Fatalf("ParseVersionJSON(null latest) = (%q, %q, %v)", cur3, latest3, ok3)
	}

	// Invalid / offline garbage output
	if _, _, _, ok4 := ParseVersionJSON("offline error: failed to connect"); ok4 {
		t.Fatalf("expected ok=false for non-JSON output")
	}

	// SelfUpdateCommand verification
	if bin, args, disp, ok := SelfUpdateCommand(InstallHomebrew); !ok || bin != "brew" || !slices.Equal(args, []string{"upgrade", "mise"}) || disp != "brew upgrade mise" {
		t.Errorf("Homebrew cmd = (%q, %v, %q, %v)", bin, args, disp, ok)
	}
	if bin, args, disp, ok := SelfUpdateCommand(InstallScript); !ok || bin != "mise" || !slices.Equal(args, []string{"self-update", "--yes"}) || disp != "mise self-update --yes" {
		t.Errorf("Script cmd = (%q, %v, %q, %v)", bin, args, disp, ok)
	}
	if _, _, _, ok := SelfUpdateCommand(InstallUnknown); ok {
		t.Errorf("Unknown method must not return supported=true")
	}
}

func TestParseSelfUpdateAuto(t *testing.T) {
	for _, enabledVal := range []string{"true", "1", "1d", "12h", "7d", "[WARN] notice\n1d\n"} {
		if got, _ := ParseSelfUpdateAuto(enabledVal); !got {
			t.Errorf("ParseSelfUpdateAuto(%q) = false, want true", enabledVal)
		}
	}
	for _, disabledVal := range []string{"", "false", "0", "none", "null", "off"} {
		if got, _ := ParseSelfUpdateAuto(disabledVal); got {
			t.Errorf("ParseSelfUpdateAuto(%q) = true, want false", disabledVal)
		}
	}
}

func TestParseUVVenvAuto(t *testing.T) {
	s1 := ParseUVVenvAuto("create|source\n", nil, true)
	if !s1.Enabled || !s1.Explicit || s1.Effective != "create|source" {
		t.Errorf("ParseUVVenvAuto(create|source) = %+v", s1)
	}
	s2 := ParseUVVenvAuto("false", nil, false)
	if s2.Enabled || s2.Explicit {
		t.Errorf("ParseUVVenvAuto(false) = %+v", s2)
	}
	s3 := ParseUVVenvAuto("", errors.New("not set"), false)
	if s3.Enabled || s3.Explicit {
		t.Errorf("ParseUVVenvAuto(err) = %+v", s3)
	}
	args := UVVenvAutoLocalArgs()
	if !slices.Contains(args, "--local") || !slices.Contains(args, "python.uv_venv_auto") {
		t.Errorf("UVVenvAutoLocalArgs must contain --local: %v", args)
	}
}
