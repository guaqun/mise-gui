package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

func clickControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v; controls: %q", label, err, tt.Texts())
	}
}

func TestToolSelectionTracksVisibleRows(t *testing.T) {
	st := NewState()
	st.Page.Set(PageTools)
	st.Tools.Set([]mise.ToolGroup{
		{Name: "python", HasMissing: true, Versions: []mise.ToolVersion{{Tool: "python", Version: "3.14.1"}}},
		{Name: "go", HasActive: true, Versions: []mise.ToolVersion{{Tool: "go", Version: "1.27.3", Installed: true}}},
		{Name: "node", Outdated: &mise.OutdatedInfo{Latest: "24"}, Versions: []mise.ToolVersion{{Tool: "node", Version: "22", Installed: true}}},
	})
	tt := ui.NewTester(func() { workspaceView(st) }, 860, 528)
	defer tt.Close()
	clickControl(t, tt, "按工具名称排序")
	goRow, _ := tt.Find("选择 go")
	pyRow, _ := tt.Find("选择 python")
	if goRow.Y <= pyRow.Y {
		t.Fatal("sort order did not change")
	}
	clickControl(t, tt, "选择 go")
	clickControl(t, tt, "全选当前结果")
	if st.SelectedTools.PeekLen() != 3 {
		t.Fatalf("expected all three tools selected, got %v", st.SelectedTools.PeekKeys())
	}
	clickControl(t, tt, "可更新")
	if names := st.selectedToolNames(); len(names) != 1 || names[0] != "node" {
		t.Fatalf("unexpected batch targets: %v", names)
	}
	clickControl(t, tt, "批量卸载")
	if !tt.HasText("以下工具") || !tt.HasText("node") {
		t.Fatalf("missing uninstall details: %q", tt.Texts())
	}
	clickControl(t, tt, "取消")
	clickControl(t, tt, "缺失")
	if st.SelectedTools.PeekLen() != 0 || !tt.HasText("3.14.1") {
		t.Fatal("missing-version filter retained hidden selections")
	}
	clickControl(t, tt, "搜索工具")
	tt.Type("go")
	if tt.HasText("安装第一个工具") {
		t.Fatal("search miss offered first install")
	}
	clickControl(t, tt, "清除筛选")
	if st.ToolQuery.Peek() != "" || st.ToolFilter.Peek() != filterAll {
		t.Fatal("filters not cleared")
	}
	clickControl(t, tt, "全选当前结果")
	st.Tools.Set(st.Tools.Peek()[:1])
	tt.Frame()
	if st.SelectedTools.PeekLen() != 1 {
		t.Fatalf("stale selections after refresh: %v", st.SelectedTools.PeekKeys())
	}
	clickControl(t, tt, "全选当前结果")
	if st.SelectedTools.PeekLen() != 0 {
		t.Fatal("deselect all failed")
	}
	if reads := tt.Untracked(); len(reads) != 0 {
		t.Fatal(reads)
	}
}

func TestExpandedToolAndInstallPreview(t *testing.T) {
	st := NewState()
	st.Page.Set(PageTools)
	st.RegistryLoaded.Set(true)
	tool := mise.ToolGroup{Name: "node", Versions: []mise.ToolVersion{
		{Tool: "node", Version: "24.1", Installed: true, InstallPath: "/tools/node/24.1"},
		{Tool: "node", Version: "20.11", Installed: true, InstallPath: "/tools/node/20.11"},
	}}
	st.Tools.Set([]mise.ToolGroup{tool})
	tt := ui.NewTester(func() { workspaceView(st) }, 860, 528)
	defer tt.Close()
	clickControl(t, tt, "版本详情 node")
	clickControl(t, tt, "复制路径 20.11")
	if tt.Clipboard() != "/tools/node/20.11" {
		t.Fatal("copied wrong path")
	}
	tool.Outdated = &mise.OutdatedInfo{Latest: "24.2"}
	st.Tools.Set([]mise.ToolGroup{tool})
	tt.Frame()
	if !tt.HasText("20.11") {
		t.Fatal("asynchronous updates collapsed version details")
	}
	clickControl(t, tt, "安装工具")
	tt.Type("npm:@team/cli")
	st.RemoteForTool.Set("npm:@team/cli")
	st.RemoteVersions.Set([]string{"2.5.0"})
	tt.Frame()
	clickControl(t, tt, "2.5.0")
	clickControl(t, tt, "全局默认")
	if !tt.HasText("mise use --global -- npm:@team/cli@2.5.0") {
		t.Fatalf("wrong install preview: %q", tt.Texts())
	}
	st.InstallTool.Set("go")
	tt.Frame()
	if len(st.RemoteVersions.Peek()) != 0 || st.RemoteForTool.Peek() != "" {
		t.Fatal("stale remote versions")
	}
	clickControl(t, tt, "取消")
	if st.InstallOpen.Peek() {
		t.Fatal("install dialog remained open")
	}
	for tool, want := range map[string]string{"go": "go@2", "node@22": "node@22", "npm:@team/cli": "npm:@team/cli@2", "npm:@team/cli@1": "npm:@team/cli@1"} {
		if got := installSpec(tool, "2"); got != want {
			t.Errorf("spec %q, want %q", got, want)
		}
	}
}

func TestEnvPathAndSecrets(t *testing.T) {
	st := NewState()
	st.Page.Set(PageEnv)
	st.EnvVars.Set([]mise.EnvVar{
		{Key: "PATH", Value: strings.Join([]string{"/a", "/b", "/c", "/last-path"}, string(os.PathListSeparator))},
		{Key: "API_TOKEN", Value: "fake-secret"},
	})
	tt := ui.NewTester(func() { workspaceView(st) }, 860, 528)
	defer tt.Close()
	if tt.HasText("last-path") {
		t.Fatal("long PATH expanded initially")
	}
	clickControl(t, tt, "显示全部 4 条路径  ▾")
	if !tt.HasText("last-path") {
		t.Fatal("PATH failed to expand")
	}
	clickControl(t, tt, "收起路径  ▴")
	clickControl(t, tt, "搜索环境变量")
	tt.Type("last-path")
	if !tt.HasExactText("/last-path") {
		t.Fatal("matching path stayed hidden")
	}
	clickControl(t, tt, "显示敏感值")
	clickControl(t, tt, "工具与版本")
	if st.ShowSecrets.Peek() {
		t.Fatal("secrets left visible after navigation")
	}
}

func TestConfigReloadGuardsEdits(t *testing.T) {
	st := NewState()
	st.Page.Set(PageConfig)
	path := filepath.Join(t.TempDir(), "mise.toml")
	st.Configs.Set([]mise.ConfigFile{{Path: path}})
	const disk = "[tools]\nnode = '22'\n"
	if err := os.WriteFile(path, []byte(disk), 0600); err != nil {
		t.Fatal(err)
	}
	st.openConfigUnchecked(path)
	tt := ui.NewTester(func() { workspaceView(st) }, 860, 528)
	defer tt.Close()
	const updated = "[tools]\nnode = '24'\n"
	if err := os.WriteFile(path, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	clickControl(t, tt, "重新加载")
	if st.EditorBuf.String() != updated {
		t.Fatal("clean file not reloaded")
	}
	st.EditorBuf.Set(disk)
	tt.Frame()
	clickControl(t, tt, "重新加载")
	clickControl(t, tt, "留在当前文件")
	if st.EditorBuf.String() != disk || !st.EditorBuf.Modified() {
		t.Fatal("lost unsaved changes on cancel")
	}
	clickControl(t, tt, "重新加载")
	clickControl(t, tt, "放弃修改并继续")
	if st.EditorBuf.String() != updated || st.EditorBuf.Modified() {
		t.Fatal("failed to reload after confirmation")
	}
}

func TestLogsFilterAndClearPreservesRunningCommand(t *testing.T) {
	st := NewState()
	st.Page.Set(PageTools)
	st.appendLog("first", "completed", false)
	st.appendLog("second", "network unavailable", true)
	id := st.startLiveLog("third")
	tt := ui.NewTester(func() { workspaceView(st) }, 860, 528)
	defer tt.Close()
	clickControl(t, tt, "日志")
	clickControl(t, tt, "只看失败")
	if tt.HasText("completed") || tt.HasText("third") {
		t.Fatal("non-failed logs still visible")
	}
	clickControl(t, tt, "复制输出")
	if tt.Clipboard() != "network unavailable" {
		t.Fatal("copied wrong output")
	}
	clickControl(t, tt, "清空已完成")
	if !tt.HasText("暂无失败记录") || len(st.Logs.Peek()) != 1 {
		t.Fatal("clear removed running entry")
	}
	clickControl(t, tt, "只看失败")
	st.updateLiveLog(id, "finished", false, false)
	tt.Frame()
	if !tt.HasText("finished") {
		t.Fatal("live entry stopped updating")
	}
}
