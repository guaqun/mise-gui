package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
	"misegui/internal/uv"
)

func TestAppViewMountsAndNavigatesCleanly(t *testing.T) {
	st := NewState()
	// Populate sample data directly so test runs deterministically without touching host mise state.
	st.MiseVersion.Set("2026.12.7 macos-arm64")
	st.Tools.Set([]mise.ToolGroup{
		{
			Name:          "go",
			HasActive:     true,
			ActiveVersion: "1.27.4",
			ActiveSource:  "/Users/demo/.config/mise/config.toml",
			Versions: []mise.ToolVersion{
				{Tool: "go", Version: "1.27.4", Installed: true, Active: true},
			},
		},
		{
			Name:      "node",
			HasActive: false,
			Outdated:  &mise.OutdatedInfo{Name: "node", Current: "20.11.0", Latest: "22.14.0"},
			Versions: []mise.ToolVersion{
				{Tool: "node", Version: "20.11.0", Installed: true, Active: false},
			},
		},
	})
	st.Configs.Set([]mise.ConfigFile{
		{Path: "/tmp/mise.toml", Tools: []string{"go"}, IsGlobal: false},
	})
	st.EnvVars.Set([]mise.EnvVar{
		{Key: "GOPATH", Value: "/Users/demo/go", Tool: "go"},
		{Key: "API_TOKEN", Value: "super-secret-value", Source: "/tmp/mise.toml"},
	})
	act := false
	shims := true
	st.DoctorReport.Set(mise.DoctorReport{
		Version:     "2026.12.7 macos-arm64",
		Activated:   &act,
		ShimsOnPath: &shims,
		Warnings: []string{
			"mise shims are shadowed by executables earlier in PATH:\n  go is shadowed by /opt/homebrew/bin/go\n  gh is shadowed by /opt/homebrew/bin/gh",
			"example warning",
		},
		RawOutput: "version: 2026.12.7\nwarnings:\n  example warning",
	})
	st.DoctorLoaded.Set(true)
	st.GoSetGobin.Set(mise.GoSetGobinSetting{Effective: true, Explicit: false})
	st.MiseSelf.Set(mise.MiseSelfInfo{
		Current:    "2026.12.7",
		Latest:     "2026.12.7",
		Status:     mise.UpdateLatest,
		BinaryPath: "/opt/homebrew/bin/mise",
		Method:     mise.InstallHomebrew,
	})
	st.SettingsLoaded.Set(true)
	st.Python.UVAvailable.Set(true)
	st.Python.UVVersion.Set("uv 0.6.10")
	st.Python.UVBinary.Set("/opt/homebrew/bin/uv")
	st.Python.Project.Set(uv.ProjectInfo{
		Dir:  "/tmp/demo-py",
		Name: "demo-py",
		Type: uv.TypeUV,
		Venv: uv.VenvInfo{
			Path:          "/tmp/demo-py/.venv",
			Status:        uv.VenvHealthy,
			PythonVersion: "3.12.8",
			PythonPath:    "/tmp/demo-py/.venv/bin/python",
		},
	})
	st.Python.Packages.Set([]uv.Package{{Name: "fastapi", Version: "0.115.0"}})
	st.Python.PackagesLoaded.Set(true)
	st.Python.Loaded.Set(true)

	// Build view without auto-running host mise commands.
	view := func() {
		ui.Row().Style(rootRow).Children(func() {
			sidebarPanel(st)
			ui.Column().Style(mainCol).Children(func() {
				headerBar(st)
				ui.Column().Style(mainCol).Children(func() {
					ui.DynamicOn(st.Page.Get, func(page string) {
						switch page {
						case PageConfig:
							configView(st)
						case PageEnv:
							envView(st)
						case PageDoctor:
							doctorView(st)
						case PagePython:
							pythonView(st)
						case PageSettings:
							settingsView(st)
						default:
							toolsView(st)
						}
					})
				})
				bottomStatusBar(st)
			})
		})
		installDialog(st)
		uninstallAlertDialog(st)
		batchUninstallAlertDialog(st)
		discardAlertDialog(st)
		overwriteAlertDialog(st)
		gobinConfirmDialog(st)
		goMigrateConfirmDialog(st)
		goSingleOverwriteConfirmDialog(st)
		selfUpdateConfirmDialog(st)
		selfUpdateAutoConfirmDialog(st)
		pythonConfirmDialogs(st)
		appCommandPalette(st)
		activityLogDialog(st)
	}

	tt := ui.NewTester(view, 1120, 740)

	// Verify tools page renders
	if !tt.HasText("go") || !tt.HasText("1.27.4") || !tt.HasText("node") {
		t.Fatalf("expected tools view to show go and node")
	}

	// Switch to Config page by clicking sidebar item
	if err := tt.Click("配置 mise.toml"); err != nil {
		t.Fatalf("click config sidebar item: %v", err)
	}
	if !tt.HasText("已加载配置") {
		t.Fatalf("expected config view header, texts: %q", tt.Texts())
	}

	// Switch to Env page by clicking sidebar item and verify secret masking
	if err := tt.Click("环境变量"); err != nil {
		t.Fatalf("click env sidebar item: %v", err)
	}
	if !tt.HasText("GOPATH") || !tt.HasText("API_TOKEN") {
		t.Fatalf("expected env vars to render, texts: %q", tt.Texts())
	}
	if tt.HasText("super-secret-value") {
		t.Fatalf("expected secret value to be masked by default")
	}
	if err := tt.Click("显示敏感值"); err != nil {
		t.Fatalf("click show secrets switch: %v", err)
	}
	if !tt.HasText("super-secret-value") {
		t.Fatalf("expected secret value to be visible when ShowSecrets is true")
	}

	// Switch to Doctor page and verify report renders with neutral GUI label & collapsed shadow group
	if err := tt.Click("健康检查"); err != nil {
		t.Fatalf("click doctor sidebar item: %v", err)
	}
	if !tt.HasText("mise doctor 诊断报告") || !tt.HasText("• example warning") {
		t.Fatalf("expected doctor view to render warning, texts: %q", tt.Texts())
	}
	if tt.HasText("Shell 未激活") {
		t.Fatalf("expected Shell 未激活 warning to be suppressed")
	}
	if !tt.HasText("GUI 进程未激活（Finder 启动属正常，终端激活状态以终端为准）") {
		t.Fatalf("expected neutral GUI activation note, texts: %q", tt.Texts())
	}
	if !tt.HasText("2 个命令被 /opt/homebrew/bin 遮蔽") {
		t.Fatalf("expected grouped shadow summary, texts: %q", tt.Texts())
	}
	if tt.HasText("• go is shadowed by /opt/homebrew/bin/go") {
		t.Fatalf("expected shadow details to be collapsed by default")
	}
	if err := tt.Click("2 个命令被 /opt/homebrew/bin 遮蔽"); err != nil {
		t.Fatalf("click shadow group to expand: %v", err)
	}
	if !tt.HasText("• go is shadowed by /opt/homebrew/bin/go") {
		t.Fatalf("expected shadow details to appear after expanding, texts: %q", tt.Texts())
	}

	// Switch to Settings page and verify GOBIN strategy UI
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click settings sidebar item: %v", err)
	}
	if !tt.HasText("Go 工具安装位置（GOBIN 策略）") || !tt.HasText("独立目录 ~/go/bin") || !tt.HasText("当前为 mise 默认（未显式设置）") {
		t.Fatalf("expected settings view to render GOBIN options, texts: %q", tt.Texts())
	}
	if !tt.HasText("mise 本体与更新") || !tt.HasText("2026.12.7") || !tt.HasText("Homebrew") || !tt.HasText("已是最新") {
		t.Fatalf("expected settings view to render mise self-update section, texts: %q", tt.Texts())
	}

	// Switch to Python page and verify workspace detail renders
	if err := tt.Click("Python 环境"); err != nil {
		t.Fatalf("click python sidebar item: %v", err)
	}
	if !tt.HasText("demo-py") || !tt.HasText("fastapi") || !tt.HasText("同步依赖 (uv sync)") {
		t.Fatalf("expected python view to render uv project details, texts: %q", tt.Texts())
	}

	// Check for untracked signal reads
	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("found untracked signal reads: %v", untracked)
	}
}

func TestNotificationTargetPage(t *testing.T) {
	if got := NotificationTargetPage("misegui:mutation:tools"); got != PageTools {
		t.Errorf("tools notif = %q, want %q", got, PageTools)
	}
	if got := NotificationTargetPage("misegui:mutation:settings"); got != PageSettings {
		t.Errorf("settings notif = %q, want %q", got, PageSettings)
	}
	if got := NotificationTargetPage("misegui:mutation:python"); got != PagePython {
		t.Errorf("python notif = %q, want %q", got, PagePython)
	}
	if got := NotificationTargetPage("unknown"); got != "" {
		t.Errorf("unknown notif = %q, want empty", got)
	}
}

func TestUpdateRecentDirs(t *testing.T) {
	// Dedup & move existing to front
	got := updateRecentDirs([]string{"/a", "/b", "/c"}, "/b", 8)
	want := []string{"/b", "/a", "/c"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%q, want %q", i, got[i], want[i])
		}
	}

	// Cap at 8 entries
	prev := []string{"/1", "/2", "/3", "/4", "/5", "/6", "/7", "/8"}
	capped := updateRecentDirs(prev, "/9", 8)
	if len(capped) != 8 || capped[0] != "/9" || capped[7] != "/7" {
		t.Fatalf("capped = %v, want length 8 starting with /9 and ending with /7", capped)
	}

	// Remove single entry
	removed := removeRecentDir([]string{"/a", "/b", "/c"}, "/b")
	if len(removed) != 2 || removed[0] != "/a" || removed[1] != "/c" {
		t.Fatalf("removed = %v, want [/a /c]", removed)
	}
}

func TestMiddleTruncatePath(t *testing.T) {
	short := "/Users/demo"
	if got := MiddleTruncatePath(short, 26); got != short {
		t.Errorf("short path changed: %q", got)
	}
	long := "/Users/example/Developer/company/example-project"
	got := MiddleTruncatePath(long, 26)
	if len([]rune(got)) != 26 || got[0] != '/' {
		t.Errorf("MiddleTruncatePath(%q, 26) = %q (len %d)", long, got, len([]rune(got)))
	}
}

func TestToolIconNormalizationAndEmbed(t *testing.T) {
	iconCases := map[string]string{
		"go":                           "go",
		"golang":                       "go",
		"nodejs":                       "node",
		"cargo":                        "rust",
		"kubernetes":                   "kubectl",
		"npm:@gltf-transform/cli":      "gltf-transform",
		"npm:@tauri-apps/cli":          "tauri",
		"npm:@tauri-apps/cli@2.0.0":    "tauri",
		"npm:pm2":                      "pm2",
		"github:cli/cli":               "cli",
		"go:golang.org/x/tools/gopls":  "gopls",
		"typescript@5":                 "typescript",
		"uv@0.6":                       "uv",
	}
	for in, want := range iconCases {
		if got := normalizeToolIconKey(in); got != want {
			t.Errorf("normalizeToolIconKey(%q) = %q, want %q", in, got, want)
		}
	}

	displayCases := map[string]string{
		"npm:@gltf-transform/cli":     "gltf-transform",
		"npm:@tauri-apps/cli":         "tauri",
		"npm:pm2":                     "pm2",
		"npm:http-server":             "http-server",
		"github:cli/cli":              "cli",
		"go:golang.org/x/tools/gopls": "gopls",
		"node":                        "node",
	}
	for in, want := range displayCases {
		if got := toolDisplayName(in); got != want {
			t.Errorf("toolDisplayName(%q) = %q, want %q", in, got, want)
		}
	}

	if got := toolMonogram("npm:@gltf-transform/cli"); got != "GL" {
		t.Errorf("toolMonogram(gltf-transform) = %q, want GL", got)
	}
	if got := toolMonogram("npm:http-server"); got != "HT" {
		t.Errorf("toolMonogram(http-server) = %q, want HT", got)
	}

	for _, key := range []string{"go", "uv", "npm:@tauri-apps/cli"} {
		if bmp := loadToolBitmap(key); bmp == nil {
			t.Errorf("expected embedded bitmap for %q to load", key)
		}
	}
	if bmp := loadToolBitmap("nonexistent-tool-xyz"); bmp != nil {
		t.Errorf("expected nil bitmap for unknown tool")
	}
}
