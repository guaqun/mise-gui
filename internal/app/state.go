package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/editor"

	"misegui/internal/mise"
	"misegui/internal/proxy"
)

const (
	PageTools    = "tools"
	PageConfig   = "config"
	PageEnv      = "env"
	PageDoctor   = "doctor"
	PagePython   = "python"
	PageSettings = "settings"
)

// UninstallTarget holds the tool version pending uninstall confirmation.
type UninstallTarget struct {
	Tool    string
	Version string
}

// LogEntry records an executed mise command and its output.
type LogEntry struct {
	ID      int
	Time    string
	Command string
	Output  string
	Failed  bool
	Running bool
}

// State holds all reactive UI state and orchestrates async mise operations.
type State struct {
	Win    *mygo.Window
	Client *mise.Client

	// Navigation & workspace
	Page           *ui.Signal[string]
	WorkDir        *ui.Signal[string]
	RecentDirs     *ui.Signal[[]string]
	MiseVersion    *ui.Signal[string]
	ThemeMode      *ui.Signal[int] // 0=System, 1=Light, 2=Dark
	CommandPalette *command.State
	FileDragHover  *ui.Signal[bool]

	// Window geometry snapshot for persistence
	winBoundsMu   sync.Mutex
	winBounds     mygo.Rectangle
	hasWinBounds  bool
	boundsSaveSeq uint64

	// Loading, errors & busy state
	Loading        *ui.Signal[bool]
	BusyMessage    *ui.Signal[string]
	BusyElapsedSec *ui.Signal[int]
	LiveOutput     *ui.Signal[string]
	ErrorMsg       *ui.Signal[string]
	ConfigListErr  *ui.Signal[string]
	EnvErr         *ui.Signal[string]

	// Refresh concurrency control (main thread only)
	refreshGen    uint64
	refreshCancel context.CancelFunc
	pendingTasks  int

	// Mutation cancellation (main thread only)
	mutationCancel context.CancelFunc

	// Remote version fetch concurrency control (main thread only)
	remoteGen    uint64
	remoteCancel context.CancelFunc

	// Doctor concurrency control (main thread only)
	doctorGen    uint64
	doctorCancel context.CancelFunc

	// Settings concurrency control (main thread only)
	settingsGen      uint64
	settingsCancel   context.CancelFunc
	selfUpdateGen    uint64
	selfUpdateCancel context.CancelFunc

	// Tools page state
	Tools                 *ui.Signal[[]mise.ToolGroup]
	ToolQuery             *ui.Signal[string]
	ToolFilter            *ui.Signal[int] // 0=All, 1=Active, 2=Outdated, 3=Missing
	FilteredTools         *ui.Memo[[]mise.ToolGroup]
	OutdatedCnt           *ui.Memo[int]
	ActiveCnt             *ui.Memo[int]
	SelectedTools         *ui.Set[string]
	ConfirmBatchUninstall *ui.Signal[bool]
	ToolsSearchRef        ui.Element

	// Install dialog state
	InstallOpen    *ui.Signal[bool]
	InstallTool    *ui.Signal[string]
	InstallVersion *ui.Signal[string]
	InstallScope   *ui.Signal[int] // 0=InstallOnly, 1=Local, 2=Global
	RegistryTools  *ui.Signal[[]mise.RegistryTool]
	RegistryLoaded *ui.Signal[bool]
	RemoteVersions *ui.Signal[[]string]
	RemoteLoading  *ui.Signal[bool]
	RemoteForTool  *ui.Signal[string]

	// Uninstall confirmation
	ConfirmUninstall *ui.Signal[bool]
	PendingUninstall *ui.Signal[UninstallTarget]

	// Unsaved config discard confirmation
	ConfirmDiscard *ui.Signal[bool]
	pendingDiscard func()

	// External config modification conflict confirmation
	ConfirmOverwrite    *ui.Signal[bool]
	loadedConfigContent string

	// Config page state
	Configs           *ui.Signal[[]mise.ConfigFile]
	SelectedConfig    *ui.Signal[string]
	ConfigReadErr     *ui.Signal[string]
	ConfigSavedNotice *ui.Signal[bool]
	EditorBuf         *editor.Buffer
	EditorState       *editor.State
	ConfigDirtyTick   *ui.Signal[int]

	// Env page state
	EnvVars      *ui.Signal[[]mise.EnvVar]
	EnvQuery     *ui.Signal[string]
	EnvFilter    *ui.Signal[int] // 0=All, 1=Config, 2=Tool, 3=DiffFromSystem
	ShowSecrets  *ui.Signal[bool]
	EnvSearchRef ui.Element

	// Doctor page state
	DoctorReport  *ui.Signal[mise.DoctorReport]
	DoctorLoading *ui.Signal[bool]
	DoctorLoaded  *ui.Signal[bool]
	DoctorErr     *ui.Signal[string]

	// Settings page state
	GoSetGobin               *ui.Signal[mise.GoSetGobinSetting]
	GoBinPath                *ui.Signal[mise.GoBinPathStatus]
	MigrableGoTools          *ui.Signal[[]mise.MigratedGoTool]
	MiseSelf                 *ui.Signal[mise.MiseSelfInfo]
	SelfUpdateChecking       *ui.Signal[bool]
	SelfUpdateAuto           *ui.Signal[bool]
	CheckUpdateOnLaunch      *ui.Signal[bool]
	ProxyMode                *ui.Signal[int] // 0=system, 1=manual, 2=direct
	ProxyURL                 *ui.Signal[string]
	ProxyNoProxy             *ui.Signal[string]
	ProxyResolved            *ui.Signal[proxy.Resolved]
	ProxyErr                 *ui.Signal[string]
	ProxyTesting             *ui.Signal[bool]
	ProxyTestResult          *ui.Signal[string]
	SettingsLoading          *ui.Signal[bool]
	SettingsLoaded           *ui.Signal[bool]
	SettingsErr              *ui.Signal[string]
	ConfirmGoBinChange       *ui.Signal[bool]
	PendingGoBinIndependent  *ui.Signal[bool]
	ConfirmGoMigrate         *ui.Signal[bool]
	ConfirmSingleGoOverwrite *ui.Signal[bool]
	PendingOverwriteGoTool   *ui.Signal[mise.MigratedGoTool]
	ConfirmSelfUpdate        *ui.Signal[bool]
	ConfirmSelfUpdateAuto    *ui.Signal[bool]
	PendingSelfUpdateAuto    *ui.Signal[bool]

	// Activity log dialog
	LogOpen   *ui.Signal[bool]
	Logs      *ui.Signal[[]LogEntry]
	nextLogID int

	// Python / uv environment state (kept in python_state.go to keep State lean)
	Python *PythonState

	// Config file mtime snapshot for external change detection
	watchMu       sync.Mutex
	watchedPaths  []string
	watchedMtimes map[string]int64
}

// NewState initializes the application state, restoring persisted workspace & preferences.
func NewState() *State {
	ps := LoadPersistedState()
	home, _ := os.UserHomeDir()
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	// When launched from Finder (.app), cwd is often "/" or empty; prefer persisted WorkDir.
	workDir := cwd
	if workDir == "" || workDir == "/" {
		if isValidDir(ps.WorkDir) {
			workDir = ps.WorkDir
		} else if isValidDir(home) {
			workDir = home
		}
	}

	recents := make([]string, 0, maxRecentDirs)
	addRecent := func(d string) {
		if d == "" {
			return
		}
		d = filepath.Clean(d)
		if !slices.Contains(recents, d) && len(recents) < maxRecentDirs {
			recents = append(recents, d)
		}
	}
	addRecent(workDir)
	for _, r := range ps.RecentDirs {
		addRecent(r)
	}
	if isValidDir(home) {
		addRecent(home)
	}

	startPage := PageTools
	switch ps.LastPage {
	case PageTools, PageConfig, PageEnv, PageDoctor, PagePython, PageSettings:
		startPage = ps.LastPage
	}

	themeIdx := 0
	switch ps.ThemeMode {
	case "light":
		themeIdx = 1
	case "dark":
		themeIdx = 2
	}

	proxyIdx := 0
	pMode := proxy.ModeSystem
	switch proxy.Mode(ps.ProxyMode) {
	case proxy.ModeManual:
		proxyIdx = 1
		pMode = proxy.ModeManual
	case proxy.ModeDirect:
		proxyIdx = 2
		pMode = proxy.ModeDirect
	}
	noProxy := strings.TrimSpace(ps.ProxyNoProxy)
	if noProxy == "" {
		noProxy = proxy.DefaultNoProxy
	}
	initProxyCfg := proxy.Config{
		Mode:      pMode,
		ManualURL: strings.TrimSpace(ps.ProxyURL),
		NoProxy:   noProxy,
	}
	proxy.SetCurrent(initProxyCfg)

	pal := command.NewState()
	pal.Label = "命令面板"
	pal.Placeholder = "搜索命令、页面或最近目录…"
	pal.EmptyText = "没有匹配的命令"

	buf := editor.NewBuffer("")
	buf.SetLanguage(editor.LanguageFor("mise.toml"))
	edState := &editor.State{
		Buffer:     buf,
		WrapGuides: []int{100},
	}

	st := &State{
		Client:                   mise.NewClient(),
		Page:                     ui.NewSignal(startPage),
		WorkDir:                  ui.NewSignal(workDir),
		RecentDirs:               ui.NewSignalFunc(recents, slices.Equal),
		MiseVersion:              ui.NewSignal("检测中…"),
		ThemeMode:                ui.NewSignal(themeIdx),
		CommandPalette:           pal,
		FileDragHover:            ui.NewSignal(false),
		Loading:                  ui.NewSignal(false),
		BusyMessage:              ui.NewSignal(""),
		BusyElapsedSec:           ui.NewSignal(0),
		LiveOutput:               ui.NewSignal(""),
		ErrorMsg:                 ui.NewSignal(""),
		ConfigListErr:            ui.NewSignal(""),
		EnvErr:                   ui.NewSignal(""),
		Tools:                    ui.NewSignalFunc([]mise.ToolGroup(nil), nil),
		ToolQuery:                ui.NewSignal(""),
		ToolFilter:               ui.NewSignal(0),
		SelectedTools:            ui.NewSet[string](),
		ConfirmBatchUninstall:    ui.NewSignal(false),
		InstallOpen:              ui.NewSignal(false),
		InstallTool:              ui.NewSignal(""),
		InstallVersion:           ui.NewSignal("latest"),
		InstallScope:             ui.NewSignal(1),
		RegistryTools:            ui.NewSignalFunc([]mise.RegistryTool(nil), nil),
		RegistryLoaded:           ui.NewSignal(false),
		RemoteVersions:           ui.NewSignalFunc([]string(nil), slices.Equal),
		RemoteLoading:            ui.NewSignal(false),
		RemoteForTool:            ui.NewSignal(""),
		ConfirmUninstall:         ui.NewSignal(false),
		PendingUninstall:         ui.NewSignal(UninstallTarget{}),
		ConfirmDiscard:           ui.NewSignal(false),
		ConfirmOverwrite:         ui.NewSignal(false),
		Configs:                  ui.NewSignalFunc([]mise.ConfigFile(nil), nil),
		SelectedConfig:           ui.NewSignal(""),
		ConfigReadErr:            ui.NewSignal(""),
		ConfigSavedNotice:        ui.NewSignal(false),
		EditorBuf:                buf,
		EditorState:              edState,
		ConfigDirtyTick:          ui.NewSignal(0),
		EnvVars:                  ui.NewSignalFunc([]mise.EnvVar(nil), nil),
		EnvQuery:                 ui.NewSignal(""),
		EnvFilter:                ui.NewSignal(0),
		ShowSecrets:              ui.NewSignal(false),
		DoctorReport:             ui.NewSignalFunc(mise.DoctorReport{}, nil),
		DoctorLoading:            ui.NewSignal(false),
		DoctorLoaded:             ui.NewSignal(false),
		DoctorErr:                ui.NewSignal(""),
		GoSetGobin:               ui.NewSignalFunc(mise.GoSetGobinSetting{Effective: true}, nil),
		GoBinPath:                ui.NewSignalFunc(mise.GoBinPathStatus{}, nil),
		MigrableGoTools:          ui.NewSignalFunc([]mise.MigratedGoTool(nil), nil),
		MiseSelf:                 ui.NewSignalFunc(mise.MiseSelfInfo{Status: mise.UpdateUnchecked, Method: mise.InstallUnknown}, nil),
		SelfUpdateChecking:       ui.NewSignal(false),
		SelfUpdateAuto:           ui.NewSignal(false),
		CheckUpdateOnLaunch:      ui.NewSignal(ps.CheckUpdateOnLaunch),
		ProxyMode:                ui.NewSignal(proxyIdx),
		ProxyURL:                 ui.NewSignal(initProxyCfg.ManualURL),
		ProxyNoProxy:             ui.NewSignal(initProxyCfg.NoProxy),
		ProxyResolved:            ui.NewSignalFunc(proxy.Resolved{SourceDesc: "检测中…"}, nil),
		ProxyErr:                 ui.NewSignal(""),
		ProxyTesting:             ui.NewSignal(false),
		ProxyTestResult:          ui.NewSignal(""),
		SettingsLoading:          ui.NewSignal(false),
		SettingsLoaded:           ui.NewSignal(false),
		SettingsErr:              ui.NewSignal(""),
		ConfirmGoBinChange:       ui.NewSignal(false),
		PendingGoBinIndependent:  ui.NewSignal(true),
		ConfirmGoMigrate:         ui.NewSignal(false),
		ConfirmSingleGoOverwrite: ui.NewSignal(false),
		PendingOverwriteGoTool:   ui.NewSignalFunc(mise.MigratedGoTool{}, nil),
		ConfirmSelfUpdate:        ui.NewSignal(false),
		ConfirmSelfUpdateAuto:    ui.NewSignal(false),
		PendingSelfUpdateAuto:    ui.NewSignal(false),
		LogOpen:                  ui.NewSignal(false),
		Logs:                     ui.NewSignalFunc([]LogEntry(nil), nil),
		Python:                   NewPythonState(ps.PythonScanRoots, workDir),
		watchedMtimes:            map[string]int64{},
	}

	if ps.WindowWidth >= 860 && ps.WindowHeight >= 560 {
		st.winBounds = mygo.Rectangle{
			X:      ps.WindowX,
			Y:      ps.WindowY,
			Width:  ps.WindowWidth,
			Height: ps.WindowHeight,
		}
		st.hasWinBounds = ps.HasWindowPos
	}

	st.FilteredTools = ui.NewMemoFunc(func() []mise.ToolGroup {
		return filterTools(st.Tools.Get(), st.ToolQuery.Get(), st.ToolFilter.Get())
	}, nil)

	st.OutdatedCnt = ui.NewMemo(func() int {
		n := 0
		for _, t := range st.Tools.Get() {
			if t.Outdated != nil {
				n++
			}
		}
		return n
	})

	st.ActiveCnt = ui.NewMemo(func() int {
		n := 0
		for _, t := range st.Tools.Get() {
			if t.HasActive {
				n++
			}
		}
		return n
	})

	return st
}

// appendLog records a completed command execution result on the main thread and returns its ID.
func (st *State) appendLog(command, output string, failed bool) int {
	st.nextLogID++
	id := st.nextLogID
	entry := LogEntry{
		ID:      id,
		Time:    time.Now().Format("15:04:05"),
		Command: command,
		Output:  strings.TrimSpace(output),
		Failed:  failed,
	}
	st.Logs.Update(func(prev []LogEntry) []LogEntry {
		out := make([]LogEntry, 0, len(prev)+1)
		out = append(out, entry)
		if len(prev) > 49 {
			prev = prev[:49]
		}
		out = append(out, prev...)
		return out
	})
	return id
}

// startLiveLog creates a running log entry and returns its ID.
func (st *State) startLiveLog(command string) int {
	st.nextLogID++
	id := st.nextLogID
	entry := LogEntry{
		ID:      id,
		Time:    time.Now().Format("15:04:05"),
		Command: command,
		Running: true,
	}
	st.Logs.Update(func(prev []LogEntry) []LogEntry {
		out := make([]LogEntry, 0, len(prev)+1)
		out = append(out, entry)
		if len(prev) > 49 {
			prev = prev[:49]
		}
		out = append(out, prev...)
		return out
	})
	return id
}

// updateLiveLog updates an existing log entry by ID on the main thread.
func (st *State) updateLiveLog(id int, output string, running, failed bool) {
	st.Logs.Update(func(prev []LogEntry) []LogEntry {
		out := make([]LogEntry, len(prev))
		copy(out, prev)
		for i := range out {
			if out[i].ID == id {
				out[i].Output = strings.TrimSpace(output)
				out[i].Running = running
				out[i].Failed = failed
				break
			}
		}
		return out
	})
}

// guardUnsaved runs action immediately if the config editor has no unsaved changes,
// or prompts the user to confirm discarding edits.
func (st *State) guardUnsaved(action func()) {
	if !st.EditorBuf.Modified() {
		action()
		return
	}
	st.pendingDiscard = action
	st.ConfirmDiscard.Set(true)
}

// ConfirmDiscardAction executes the deferred action after user confirms discarding edits.
func (st *State) ConfirmDiscardAction() {
	fn := st.pendingDiscard
	st.pendingDiscard = nil
	if fn != nil {
		st.EditorBuf.MarkSaved()
		st.ConfigDirtyTick.Update(func(v int) int { return v + 1 })
		fn()
	}
}

// SetWorkDir switches the active project directory (guarding unsaved edits) and reloads all mise data.
func (st *State) SetWorkDir(c *ui.Context, dir string) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "" || dir == st.WorkDir.Peek() {
		return
	}
	st.guardUnsaved(func() {
		st.WorkDir.Set(dir)
		c.Toast("已切换目录 · " + ShortPath(dir))
		st.RecentDirs.Update(func(prev []string) []string {
			return updateRecentDirs(prev, dir, maxRecentDirs)
		})
		go st.PersistNow()
		st.SelectedTools.Clear()
		st.InstallOpen.Set(false)
		st.Tools.Set(nil)
		st.Configs.Set(nil)
		st.EnvVars.Set(nil)
		st.ShowSecrets.Set(false)
		st.ToolQuery.Set("")
		st.ToolFilter.Set(0)
		st.EnvQuery.Set("")
		st.EnvFilter.Set(0)
		st.SelectedConfig.Set("")
		st.EditorBuf.Reset("")
		st.EditorBuf.MarkSaved()
		st.EditorState.SetDiagnostics(st.EditorBuf.Version(), nil)
		st.EditorState.Refresh()
		st.doctorGen++
		if st.doctorCancel != nil {
			st.doctorCancel()
		}
		st.DoctorLoading.Set(false)
		st.DoctorLoaded.Set(false)
		st.DoctorReport.Set(mise.DoctorReport{})
		st.settingsGen++
		if st.settingsCancel != nil {
			st.settingsCancel()
		}
		st.SettingsLoading.Set(false)
		st.SettingsLoaded.Set(false)
		st.Python.ResetProjectView()
		st.refreshPage(c)
	})
}

// Keep toolbar, command palette, retry and keyboard refresh in sync.
func (st *State) refreshPage(c *ui.Context) {
	st.RefreshAll(c)
	switch st.Page.Peek() {
	case PageDoctor:
		st.RunDoctor(c)
	case PagePython:
		st.Python.LoadProject(c, st)
	case PageSettings:
		st.LoadSettings(c)
	}
}

// AttachWindow binds the mygo.Window and persists window size/position on resize and move.
func (st *State) AttachWindow(win *mygo.Window) {
	st.Win = win
	if win == nil {
		return
	}
	saveBounds := func() {
		b := win.Bounds()
		if b.Width < 200 || b.Height < 200 {
			return
		}
		st.winBoundsMu.Lock()
		st.winBounds = b
		st.hasWinBounds = true
		st.boundsSaveSeq++
		seq := st.boundsSaveSeq
		st.winBoundsMu.Unlock()

		// Debounce disk writes while dragging/resizing window.
		go func() {
			time.Sleep(400 * time.Millisecond)
			st.winBoundsMu.Lock()
			match := st.boundsSaveSeq == seq
			st.winBoundsMu.Unlock()
			if match {
				st.PersistNow()
			}
		}()
	}
	win.OnResize(saveBounds)
	win.OnMove(saveBounds)
}

// PersistNow saves workspace, recent directories, active page, theme mode, and window geometry.
func (st *State) PersistNow() {
	themeStr := "system"
	switch st.ThemeMode.Peek() {
	case 1:
		themeStr = "light"
	case 2:
		themeStr = "dark"
	}
	st.winBoundsMu.Lock()
	b := st.winBounds
	hasPos := st.hasWinBounds
	st.winBoundsMu.Unlock()

	pModeStr := string(proxyModeFromIndex(st.ProxyMode.Peek()))
	savePersistedState(PersistedState{
		WorkDir:             st.WorkDir.Peek(),
		RecentDirs:          slices.Clone(st.RecentDirs.Peek()),
		PythonScanRoots:     slices.Clone(st.Python.ScanRoots.Peek()),
		LastPage:            st.Page.Peek(),
		ThemeMode:           themeStr,
		CheckUpdateOnLaunch: st.CheckUpdateOnLaunch.Peek(),
		ProxyMode:           pModeStr,
		ProxyURL:            strings.TrimSpace(st.ProxyURL.Peek()),
		ProxyNoProxy:        strings.TrimSpace(st.ProxyNoProxy.Peek()),
		WindowWidth:         b.Width,
		WindowHeight:        b.Height,
		WindowX:             b.X,
		WindowY:             b.Y,
		HasWindowPos:        hasPos,
	})
}

// ApplyTheme applies ThemeMode (0=System, 1=Light, 2=Dark) to the window context.
func (st *State) ApplyTheme(c *ui.Context, mode int) {
	switch mode {
	case 1:
		c.SetTheme(ui.LightTheme())
	case 2:
		c.SetTheme(ui.DarkTheme())
	default:
		c.SetTheme(nil)
	}
}

// sendNotification dispatches a best-effort native OS notification with a stable ID when running in a real window.
func (st *State) sendNotification(id, title, body string) {
	if st.Win == nil {
		return
	}
	if id == "" {
		id = "misegui:mutation:tools"
	}
	go func() {
		_ = mygo.NewNotification(mygo.NotificationOptions{
			ID:    id,
			Title: title,
			Body:  body,
		}).Show()
	}()
}

// NotificationTargetPage returns the page associated with a notification ID, or "" if unchanged.
func NotificationTargetPage(id string) string {
	switch id {
	case "misegui:mutation:settings":
		return PageSettings
	case "misegui:mutation:config":
		return PageConfig
	case "misegui:mutation:doctor":
		return PageDoctor
	case "misegui:mutation:python":
		return PagePython
	case "misegui:mutation:tools":
		return PageTools
	default:
		return ""
	}
}

// HandleNotificationClick navigates to the relevant page when the user clicks a notification.
func (st *State) HandleNotificationClick(id string) {
	if page := NotificationTargetPage(id); page != "" {
		st.Page.Set(page)
	}
}

// HandleDroppedPaths switches WorkDir to the first dropped folder (or parent dir of a dropped file).
func (st *State) HandleDroppedPaths(c *ui.Context, paths []string) {
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		target := p
		if !info.IsDir() {
			target = filepath.Dir(p)
		}
		if isValidDir(target) {
			st.SetWorkDir(c, target)
			return
		}
	}
}

// RemoveRecentDir removes a single path from RecentDirs and persists the change.
func (st *State) RemoveRecentDir(dir string) {
	st.RecentDirs.Update(func(prev []string) []string {
		return removeRecentDir(prev, dir)
	})
	go st.PersistNow()
}

// ClearRecentDirs empties RecentDirs and persists the change.
func (st *State) ClearRecentDirs() {
	st.RecentDirs.Set(nil)
	go st.PersistNow()
}

// ChooseWorkDir opens the native OS directory picker in a goroutine and switches WorkDir.
func (st *State) ChooseWorkDir(c *ui.Context) {
	cur := st.WorkDir.Peek()
	win := st.Win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       "选择项目目录",
			DefaultPath: cur,
			ButtonLabel: "选择目录",
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() {
			st.SetWorkDir(c, paths[0])
		})
	}()
}

// LoadVersion fetches the installed mise CLI version once.
func (st *State) LoadVersion(c *ui.Context) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ver, err := st.Client.Version(ctx)
		c.Post(func() {
			if err != nil {
				st.MiseVersion.Set("未找到 mise")
				return
			}
			st.MiseVersion.Set(ver)
		})
	}()
}

// RefreshAll reloads tools, outdated status, config files, and environment variables in parallel.
// Stale responses from earlier directories/refreshes are cancelled and discarded via generation ID.
func (st *State) RefreshAll(c *ui.Context) {
	if st.refreshCancel != nil {
		st.refreshCancel()
	}
	st.refreshGen++
	gen := st.refreshGen
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	st.refreshCancel = cancel

	workDir := st.WorkDir.Peek()
	st.Loading.Set(true)
	st.ErrorMsg.Set("")
	st.ConfigListErr.Set("")
	st.EnvErr.Set("")
	st.pendingTasks = 3 // ls, config, env determine Loading; outdated merges asynchronously

	finishPrimary := func() {
		st.pendingTasks--
		if st.pendingTasks <= 0 {
			st.Loading.Set(false)
		}
	}

	var outdatedMu sync.Mutex
	var outdatedMap map[string]mise.OutdatedInfo

	// 1) mise ls --json
	go func() {
		tools, err := st.Client.ListTools(ctx, workDir)
		c.Post(func() {
			if gen != st.refreshGen {
				return
			}
			finishPrimary()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.ErrorMsg.Set(err.Error())
				st.appendLog("mise ls --json", err.Error(), true)
				return
			}
			outdatedMu.Lock()
			om := outdatedMap
			outdatedMu.Unlock()
			if len(om) > 0 {
				for i := range tools {
					if info, ok := om[tools[i].Name]; ok {
						cp := info
						tools[i].Outdated = &cp
					}
				}
			}
			st.Tools.Set(tools)
		})
	}()

	// 2) mise outdated --json (runs concurrently without blocking ls/config/env)
	go func() {
		om, err := st.Client.ListOutdated(ctx, workDir)
		if err == nil {
			outdatedMu.Lock()
			outdatedMap = om
			outdatedMu.Unlock()
		}
		c.Post(func() {
			if gen != st.refreshGen {
				return
			}
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					st.appendLog("mise outdated --json", err.Error(), true)
				}
				return
			}
			if len(om) == 0 {
				return
			}
			cur := st.Tools.Peek()
			if len(cur) == 0 {
				return
			}
			updated := make([]mise.ToolGroup, len(cur))
			copy(updated, cur)
			for i := range updated {
				if info, ok := om[updated[i].Name]; ok {
					cp := info
					updated[i].Outdated = &cp
				} else {
					updated[i].Outdated = nil
				}
			}
			st.Tools.Set(updated)
		})
	}()

	// 3) mise config ls --json
	go func() {
		configs, err := st.Client.ListConfigs(ctx, workDir)
		c.Post(func() {
			if gen != st.refreshGen {
				return
			}
			finishPrimary()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.ConfigListErr.Set(err.Error())
				st.appendLog("mise config ls --json", err.Error(), true)
				return
			}
			st.Configs.Set(configs)
			st.updateWatchedConfigs(workDir, configs)

			curCfg := st.SelectedConfig.Peek()
			found := false
			for _, cfg := range configs {
				if cfg.Path == curCfg {
					found = true
					break
				}
			}
			if found {
				// Preserve unsaved editor edits on refresh!
				if !st.EditorBuf.Modified() {
					st.openConfigUnchecked(curCfg)
				}
			} else if len(configs) > 0 {
				if !st.EditorBuf.Modified() {
					st.openConfigUnchecked(configs[0].Path)
				}
			} else if !st.EditorBuf.Modified() {
				st.SelectedConfig.Set("")
				st.EditorBuf.Reset("")
				st.EditorBuf.MarkSaved()
				st.EditorState.Refresh()
			}
		})
	}()

	// 4) mise env --json-extended
	go func() {
		envs, err := st.Client.ListEnv(ctx, workDir)
		c.Post(func() {
			if gen != st.refreshGen {
				return
			}
			finishPrimary()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.EnvErr.Set(err.Error())
				st.appendLog("mise env", err.Error(), true)
				return
			}
			st.EnvVars.Set(envs)
		})
	}()
}

// TrustCurrentDir runs `mise trust` in the active working directory and refreshes.
func (st *State) TrustCurrentDir(c *ui.Context) {
	st.RunMutation(c, "信任当前目录配置 (mise trust)", func(ctx context.Context, wd string, _ func(string)) (string, error) {
		return st.Client.Trust(ctx, wd)
	})
}

// RunDoctor executes `mise doctor` asynchronously with generation tracking.
func (st *State) RunDoctor(c *ui.Context) {
	if st.doctorCancel != nil {
		st.doctorCancel()
	}
	st.doctorGen++
	gen := st.doctorGen
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	st.doctorCancel = cancel

	workDir := st.WorkDir.Peek()
	st.DoctorLoading.Set(true)
	st.DoctorErr.Set("")

	go func() {
		defer cancel()
		rep, err := st.Client.Doctor(ctx, workDir)
		c.Post(func() {
			if gen != st.doctorGen {
				return
			}
			st.DoctorLoading.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.DoctorErr.Set(err.Error())
				st.appendLog("mise doctor", err.Error(), true)
				return
			}
			st.DoctorReport.Set(rep)
			st.DoctorLoaded.Set(true)
		})
	}()
}

// LoadSettings reads mise settings (go.set_gobin), checks ~/go/bin PATH hints, and scans migrable Go tools.
func (st *State) LoadSettings(c *ui.Context) {
	if st.settingsCancel != nil {
		st.settingsCancel()
	}
	st.settingsGen++
	gen := st.settingsGen
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	st.settingsCancel = cancel

	workDir := st.WorkDir.Peek()
	envSnapshot := slices.Clone(st.EnvVars.Peek())
	st.SettingsLoading.Set(true)
	st.SettingsErr.Set("")

	go func() {
		defer cancel()
		setting, err := st.Client.GetGoSetGobin(ctx, workDir)
		pathStatus := mise.CheckGoBinInShell(envSnapshot)
		tools := mise.ScanMiseGoTools("", "")
		selfInfo := st.Client.InspectSelf(ctx)
		autoUpdate := false
		if selfInfo.Method == mise.InstallScript {
			autoUpdate, _ = st.Client.GetSelfUpdateAuto(ctx, workDir)
		}

		c.Post(func() {
			if gen != st.settingsGen {
				return
			}
			st.SettingsLoading.Set(false)
			// Preserve any previously checked Latest/Status if Current didn't change
			prevSelf := st.MiseSelf.Peek()
			if prevSelf.Current != "" && prevSelf.Current == selfInfo.Current && prevSelf.Status != mise.UpdateUnchecked {
				selfInfo.Latest = prevSelf.Latest
				selfInfo.Status = prevSelf.Status
			}
			st.MiseSelf.Set(selfInfo)
			st.SelfUpdateAuto.Set(autoUpdate)

			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.SettingsErr.Set(err.Error())
				st.appendLog("mise settings get go.set_gobin", err.Error(), true)
				return
			}
			st.GoSetGobin.Set(setting)
			st.GoBinPath.Set(pathStatus)
			st.MigrableGoTools.Set(tools)
			st.SettingsLoaded.Set(true)
			st.RefreshProxyPreview(c)
		})
	}()
}

func proxyModeFromIndex(idx int) proxy.Mode {
	switch idx {
	case 1:
		return proxy.ModeManual
	case 2:
		return proxy.ModeDirect
	default:
		return proxy.ModeSystem
	}
}

func (st *State) currentProxyConfig() proxy.Config {
	noProxy := strings.TrimSpace(st.ProxyNoProxy.Peek())
	if noProxy == "" {
		noProxy = proxy.DefaultNoProxy
	}
	return proxy.Config{
		Mode:      proxyModeFromIndex(st.ProxyMode.Peek()),
		ManualURL: strings.TrimSpace(st.ProxyURL.Peek()),
		NoProxy:   noProxy,
	}
}

// RefreshProxyPreview re-reads macOS system proxy and updates ProxyResolved for display.
func (st *State) RefreshProxyPreview(c *ui.Context) {
	cfg := st.currentProxyConfig()
	go func() {
		var sys proxy.SystemProxy
		if cfg.Mode == proxy.ModeSystem {
			sys = proxy.ReadSystemProxy()
		}
		res := proxy.Resolve(cfg, sys, os.Environ())
		c.Post(func() {
			st.ProxyResolved.Set(res)
		})
	}()
}

// ApplyProxyMode handles switching between System / Manual / Direct modes.
func (st *State) ApplyProxyMode(c *ui.Context, modeIdx int) {
	st.ProxyErr.Set("")
	st.ProxyTestResult.Set("")
	mode := proxyModeFromIndex(modeIdx)
	if mode == proxy.ModeManual {
		raw := strings.TrimSpace(st.ProxyURL.Peek())
		if raw != "" {
			if err := proxy.ValidateManualURL(raw); err != nil {
				st.ProxyErr.Set(err.Error())
			}
		}
	}
	// Always sync active proxy config so runtime matches the UI mode (invalid manual resolves to direct).
	proxy.SetCurrent(st.currentProxyConfig())
	go st.PersistNow()
	st.RefreshProxyPreview(c)
}

// SaveManualProxy validates and persists manual proxy URL and NO_PROXY.
func (st *State) SaveManualProxy(c *ui.Context) {
	raw := strings.TrimSpace(st.ProxyURL.Peek())
	if err := proxy.ValidateManualURL(raw); err != nil {
		st.ProxyErr.Set(err.Error())
		return
	}
	st.ProxyErr.Set("")
	st.ProxyTestResult.Set("")
	proxy.SetCurrent(st.currentProxyConfig())
	go st.PersistNow()
	st.RefreshProxyPreview(c)
	c.Toast("已保存代理配置: " + proxy.Redact(raw))
}

// TestProxyConnection tests connectivity to https://github.com using the active resolved proxy.
func (st *State) TestProxyConnection(c *ui.Context) {
	if st.ProxyTesting.Peek() {
		return
	}
	cfg := st.currentProxyConfig()
	if cfg.Mode == proxy.ModeManual {
		if err := proxy.ValidateManualURL(cfg.ManualURL); err != nil {
			st.ProxyErr.Set(err.Error())
			return
		}
	}
	st.ProxyTesting.Set(true)
	st.ProxyTestResult.Set("正在测试连接…")
	go func() {
		var sys proxy.SystemProxy
		if cfg.Mode == proxy.ModeSystem {
			sys = proxy.ReadSystemProxy()
		}
		res := proxy.Resolve(cfg, sys, os.Environ())
		elapsed, note, err := proxy.TestConnection(context.Background(), res)
		c.Post(func() {
			st.ProxyTesting.Set(false)
			st.ProxyResolved.Set(res)
			if err != nil {
				st.ProxyTestResult.Set(fmt.Sprintf("连接失败 (%dms): %s", elapsed.Milliseconds(), err.Error()))
				return
			}
			st.ProxyTestResult.Set(fmt.Sprintf("连接成功 (%dms) · %s", elapsed.Milliseconds(), note))
		})
	}()
}

// CheckMiseUpdate manually checks for a newer mise release via `mise version --json`.
// Offline or unsupported versions quietly report UpdateUnavailable without error popups.
func (st *State) CheckMiseUpdate(c *ui.Context) {
	if st.selfUpdateCancel != nil {
		st.selfUpdateCancel()
	}
	st.selfUpdateGen++
	gen := st.selfUpdateGen
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	st.selfUpdateCancel = cancel

	workDir := st.WorkDir.Peek()
	st.SelfUpdateChecking.Set(true)

	go func() {
		defer cancel()
		info, err := st.Client.CheckMiseUpdate(ctx, workDir)
		c.Post(func() {
			if gen != st.selfUpdateGen {
				return
			}
			st.SelfUpdateChecking.Set(false)
			if errors.Is(err, context.Canceled) {
				return
			}
			st.MiseSelf.Set(info)
			if info.RawVersion != "" {
				st.MiseVersion.Set(info.RawVersion)
			}
		})
	}()
}

// RunMiseSelfUpdate upgrades mise itself via the appropriate method (brew or mise self-update)
// and verifies whether the installed version actually changed afterward.
func (st *State) RunMiseSelfUpdate(c *ui.Context) {
	info := st.MiseSelf.Peek()
	oldVer := info.Current
	method := info.Method
	_, _, displayCmd, ok := mise.SelfUpdateCommand(method)
	if !ok {
		c.Toast("未知的 mise 安装方式，请参考官方文档手动升级")
		return
	}
	label := fmt.Sprintf("升级 mise 本体 (%s)", displayCmd)
	st.RunMutation(c, label, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		out, err := st.Client.UpgradeMiseSelf(ctx, wd, method, onLine)
		if err != nil {
			return out, err
		}
		// Re-check mise version immediately after upgrade to report real outcome
		afterCtx, afterCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer afterCancel()
		afterInfo, _ := st.Client.CheckMiseUpdate(afterCtx, wd)
		c.Post(func() {
			st.MiseSelf.Set(afterInfo)
			if afterInfo.RawVersion != "" {
				st.MiseVersion.Set(afterInfo.RawVersion)
			}
			if afterInfo.Current != "" && oldVer != "" && afterInfo.Current != oldVer {
				c.Toast(fmt.Sprintf("mise 本体已升级: %s → %s", oldVer, afterInfo.Current))
			} else if afterInfo.Current != "" && afterInfo.Current == oldVer {
				hint := fmt.Sprintf("命令已完成，当前版本仍为 %s", afterInfo.Current)
				switch method {
				case mise.InstallHomebrew:
					hint += "（Homebrew 仓库可能尚未同步最新版）"
				case mise.InstallScript:
					hint += "（mise self-update 默认跳过发布不满 24 小时的版本，属正常保护机制）"
				}
				c.AddToast(ui.Toast{
					Title:       "mise 版本未变化",
					Description: hint,
					Timeout:     6 * time.Second,
				})
			}
		})
		return out, nil
	})
}

// ApplySelfUpdateAuto toggles mise's built-in `self_update.auto` setting (official script install only).
func (st *State) ApplySelfUpdateAuto(c *ui.Context, enabled bool) {
	label := "关闭 mise 自动更新 (self_update.auto = false)"
	if enabled {
		label = "开启 mise 自动更新 (self_update.auto = true)"
	}
	st.RunMutation(c, label, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		out, err := st.Client.SetSelfUpdateAuto(ctx, wd, enabled, onLine)
		if err == nil {
			c.Post(func() { st.SelfUpdateAuto.Set(enabled) })
		}
		return out, err
	})
}

// ApplyGoBinSetting writes go.set_gobin via `mise settings set/unset`, then refreshes mise state and settings.
func (st *State) ApplyGoBinSetting(c *ui.Context, independentDir bool) {
	label := "恢复 Go 工具默认位置 (mise settings unset go.set_gobin)"
	if independentDir {
		label = "设置 Go 工具独立目录 ~/go/bin (mise settings set go.set_gobin false)"
	}
	st.RunMutation(c, label, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		out, err := st.Client.SetGoSetGobin(ctx, wd, independentDir, onLine)
		if err == nil {
			c.Post(func() { st.LoadSettings(c) })
		}
		return out, err
	})
}

// MigratePendingGoTools copies only pending Go binaries (missing in ~/go/bin) without overwriting or removing originals.
func (st *State) MigratePendingGoTools(c *ui.Context) {
	pending, _ := mise.PartitionMigratedGoTools(st.MigrableGoTools.Peek())
	if len(pending) == 0 {
		c.Toast("没有待迁移的 Go 工具")
		return
	}
	go func() {
		copied, skipped, err := mise.CopyGoToolsToGoBin(pending)
		c.Post(func() {
			if err != nil {
				st.appendLog("migrate go tools", err.Error(), true)
				c.AddToast(ui.Toast{Title: "迁移失败", Description: err.Error(), Type: "error"})
				return
			}
			msg := fmt.Sprintf("已复制 %d 个待迁移工具到 ~/go/bin", copied)
			if skipped > 0 {
				msg += fmt.Sprintf("（跳过 %d 个已存在）", skipped)
			}
			st.appendLog("migrate go tools", msg, false)
			c.Toast(msg)
			st.LoadSettings(c)
		})
	}()
}

// OverwriteSingleGoTool replaces one existing tool in ~/go/bin with the installs copy after explicit confirmation.
func (st *State) OverwriteSingleGoTool(c *ui.Context, tool mise.MigratedGoTool) {
	if tool.Name == "" || tool.SourcePath == "" {
		return
	}
	go func() {
		err := mise.OverwriteSingleGoTool(tool)
		c.Post(func() {
			if err != nil {
				st.appendLog("overwrite go tool "+tool.Name, err.Error(), true)
				c.AddToast(ui.Toast{Title: "覆盖失败", Description: err.Error(), Type: "error"})
				return
			}
			msg := fmt.Sprintf("已用 Go %s 中的 %s 覆盖 ~/go/bin", tool.GoVersion, tool.Name)
			st.appendLog("overwrite go tool "+tool.Name, msg, false)
			c.Toast(msg)
			st.LoadSettings(c)
		})
	}()
}

// LoadRegistry lazily loads `mise registry` for the Install dialog.
func (st *State) LoadRegistry(c *ui.Context) {
	if st.RegistryLoaded.Peek() {
		return
	}
	workDir := st.WorkDir.Peek()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		list, err := st.Client.ListRegistry(ctx, workDir)
		c.Post(func() {
			if err == nil {
				st.RegistryTools.Set(list)
				st.RegistryLoaded.Set(true)
			}
		})
	}()
}

func (st *State) resetRemoteVersions() {
	if st.remoteCancel != nil {
		st.remoteCancel()
		st.remoteCancel = nil
	}
	st.remoteGen++
	st.RemoteLoading.Set(false)
	st.RemoteForTool.Set("")
	st.RemoteVersions.Set(nil)
}

func (st *State) openInstall(c *ui.Context, name string) {
	st.resetRemoteVersions()
	st.InstallTool.Set(name)
	st.InstallVersion.Set("latest")
	st.InstallOpen.Set(true)
	if name == "" {
		st.LoadRegistry(c)
	} else {
		st.FetchRemoteVersions(c, name)
	}
}

// FetchRemoteVersions loads available versions for a tool via `mise ls-remote`.
// Earlier in-flight requests are cancelled and discarded via generation ID.
func (st *State) FetchRemoteVersions(c *ui.Context, tool string) {
	tool = strings.TrimSpace(tool)
	if err := mise.ValidateToolSpec(tool); err != nil {
		c.AddToast(ui.Toast{Title: "工具名称无效", Description: err.Error(), Type: "error"})
		return
	}
	if st.remoteCancel != nil {
		st.remoteCancel()
	}
	st.remoteGen++
	gen := st.remoteGen
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	st.remoteCancel = cancel

	workDir := st.WorkDir.Peek()
	st.RemoteLoading.Set(true)
	st.RemoteForTool.Set(tool)
	st.RemoteVersions.Set(nil)

	go func() {
		defer cancel()
		vers, err := st.Client.ListRemoteVersions(ctx, workDir, tool)
		c.Post(func() {
			if gen != st.remoteGen {
				return
			}
			st.RemoteLoading.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				c.AddToast(ui.Toast{
					Title:       "获取版本列表失败",
					Description: err.Error(),
					Type:        "error",
				})
				return
			}
			st.RemoteVersions.Set(vers)
		})
	}()
}

// RunMutation executes a modifying mise command with default 5-minute timeout and RefreshAll callback.
func (st *State) RunMutation(c *ui.Context, label string, fn func(ctx context.Context, workDir string, onLine func(string)) (string, error)) {
	st.RunMutationEx(c, label, label, 5*time.Minute, func() { st.RefreshAll(c) }, fn)
}

// RunMutationEx executes a modifying CLI command asynchronously with streaming output, elapsed timer,
// cancellation, real command logging, custom timeout, and custom post-success refresh callback.
func (st *State) RunMutationEx(
	c *ui.Context,
	label, command string,
	timeout time.Duration,
	refresh func(),
	fn func(ctx context.Context, workDir string, onLine func(string)) (string, error),
) {
	if st.BusyMessage.Peek() != "" {
		c.Toast("已有任务正在执行，请稍候或先取消当前任务")
		return
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if strings.TrimSpace(command) == "" {
		command = label
	}
	workDir := st.WorkDir.Peek()
	notifID := "misegui:mutation:" + st.Page.Peek()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	st.mutationCancel = cancel
	st.BusyMessage.Set(label)
	st.BusyElapsedSec.Set(0)
	st.LiveOutput.Set("")
	logID := st.startLiveLog(command)

	// Elapsed time ticker while mutation is running
	stopTimer := make(chan struct{})
	startTime := time.Now()
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopTimer:
				return
			case <-ticker.C:
				sec := int(time.Since(startTime).Seconds())
				c.Post(func() {
					if st.BusyMessage.Peek() != "" {
						st.BusyElapsedSec.Set(sec)
					}
				})
			}
		}
	}()

	var lineBuf strings.Builder
	var lineMu sync.Mutex
	var lastPost time.Time

	onLine := func(line string) {
		lineMu.Lock()
		if lineBuf.Len() > 0 {
			lineBuf.WriteByte('\n')
		}
		lineBuf.WriteString(line)
		// Throttle UI updates to ~10Hz during noisy downloads.
		now := time.Now()
		shouldPost := now.Sub(lastPost) >= 100*time.Millisecond
		var snapshot string
		if shouldPost {
			lastPost = now
			snapshot = lineBuf.String()
		}
		lineMu.Unlock()

		if shouldPost {
			trimmed := strings.TrimSpace(line)
			c.Post(func() {
				if trimmed != "" {
					st.LiveOutput.Set(trimmed)
				}
				st.updateLiveLog(logID, snapshot, true, false)
			})
		}
	}

	go func() {
		defer cancel()
		out, err := fn(ctx, workDir, onLine)
		close(stopTimer)
		c.Post(func() {
			st.mutationCancel = nil
			st.BusyMessage.Set("")
			st.BusyElapsedSec.Set(0)
			st.LiveOutput.Set("")
			if errors.Is(err, context.Canceled) {
				st.updateLiveLog(logID, out+"\n[已取消]", false, true)
				c.Toast("已取消: " + label)
				return
			}
			if err != nil {
				st.updateLiveLog(logID, out+"\n"+err.Error(), false, true)
				c.AddToast(ui.Toast{
					Title:       label + " 失败",
					Description: err.Error(),
					Type:        "error",
					Timeout:     6 * time.Second,
				})
				st.sendNotification(notifID, "mise GUI · 执行失败", label)
				return
			}
			st.updateLiveLog(logID, out, false, false)
			c.Toast(label + " 完成")
			st.sendNotification(notifID, "mise GUI · 执行完成", label)
			if refresh != nil {
				refresh()
			}
		})
	}()
}

// BatchUpgradeSelected upgrades all currently selected tools sequentially.
func (st *State) BatchUpgradeSelected(c *ui.Context) {
	names := st.selectedToolNames()
	if len(names) == 0 {
		return
	}
	st.SelectedTools.Clear()
	label := fmt.Sprintf("批量升级 %d 个工具 (%s)", len(names), strings.Join(names, ", "))
	st.RunMutation(c, label, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		var all strings.Builder
		for _, name := range names {
			out, err := st.Client.Upgrade(ctx, wd, name, onLine)
			if out != "" {
				all.WriteString(out)
				all.WriteByte('\n')
			}
			if err != nil {
				return all.String(), err
			}
		}
		return all.String(), nil
	})
}

// BatchUninstallSelected uninstalls all installed versions of the currently selected tools.
func (st *State) BatchUninstallSelected(c *ui.Context) {
	names := st.selectedToolNames()
	if len(names) == 0 {
		return
	}
	nameSet := make(map[string]bool, len(names))
	for _, n := range names {
		nameSet[n] = true
	}
	var specs []string
	for _, g := range st.Tools.Peek() {
		if !nameSet[g.Name] {
			continue
		}
		for _, v := range g.Versions {
			if v.Installed {
				specs = append(specs, v.Tool+"@"+v.Version)
			}
		}
	}
	st.SelectedTools.Clear()
	if len(specs) == 0 {
		c.Toast("所选工具没有已安装的版本")
		return
	}
	label := fmt.Sprintf("批量卸载 %d 个版本", len(specs))
	st.RunMutation(c, label, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		var all strings.Builder
		for _, spec := range specs {
			out, err := st.Client.Uninstall(ctx, wd, spec, onLine)
			if out != "" {
				all.WriteString(out)
				all.WriteByte('\n')
			}
			if err != nil {
				return all.String(), err
			}
		}
		return all.String(), nil
	})
}

func (st *State) selectedToolNames() []string {
	var out []string
	for _, g := range st.Tools.Peek() {
		if st.SelectedTools.Has(g.Name) {
			out = append(out, g.Name)
		}
	}
	return out
}

// CancelMutation cancels the currently running long mutation command, if any.
func (st *State) CancelMutation(c *ui.Context) {
	if st.mutationCancel != nil {
		st.mutationCancel()
	}
}

// OpenConfig loads a config file into the code editor, prompting if unsaved edits exist.
func (st *State) OpenConfig(c *ui.Context, path string) {
	if path == st.SelectedConfig.Peek() {
		return
	}
	st.guardUnsaved(func() {
		st.openConfigUnchecked(path)
	})
}

func (st *State) openConfigUnchecked(path string) {
	st.SelectedConfig.Set(path)
	st.ConfigReadErr.Set("")
	content, err := mise.ReadConfigFile(path)
	if err != nil {
		st.ConfigReadErr.Set(err.Error())
		st.EditorBuf.Reset("")
		st.EditorBuf.MarkSaved()
		st.EditorState.Refresh()
		return
	}
	st.EditorBuf.SetLanguage(editor.LanguageFor(filepath.Base(path)))
	st.EditorBuf.Reset(content)
	st.EditorBuf.MarkSaved()
	st.EditorState.SetDiagnostics(st.EditorBuf.Version(), nil)
	st.EditorState.Refresh()
	st.loadedConfigContent = content
	st.ConfigDirtyTick.Update(func(v int) int { return v + 1 })
}

// SaveCurrentConfig checks for external modifications, then validates and atomically writes the buffer.
func (st *State) SaveCurrentConfig(c *ui.Context) {
	path := st.SelectedConfig.Peek()
	if path == "" {
		return
	}
	if diskContent, err := mise.ReadConfigFile(path); err == nil && diskContent != st.loadedConfigContent {
		st.ConfirmOverwrite.Set(true)
		return
	}
	st.ForceSaveCurrentConfig(c)
}

var tomlLineRe = regexp.MustCompile(`第\s*(\d+)\s*行`)

// ForceSaveCurrentConfig validates and atomically writes the editor buffer back to disk without conflict prompt.
func (st *State) ForceSaveCurrentConfig(c *ui.Context) {
	path := st.SelectedConfig.Peek()
	if path == "" {
		return
	}
	content := st.EditorBuf.String()
	if err := mise.SaveConfigFile(path, content); err != nil {
		// Highlight & jump to the failing TOML line in the editor when line number is reported.
		if m := tomlLineRe.FindStringSubmatch(err.Error()); len(m) == 2 {
			if ln, convErr := strconv.Atoi(m[1]); convErr == nil && ln >= 1 {
				lineIdx := ln - 1
				if lineIdx >= st.EditorBuf.LineCount() {
					lineIdx = st.EditorBuf.LineCount() - 1
				}
				start := st.EditorBuf.Offset(editor.Pos{Line: lineIdx, Col: 0})
				end := start + len(st.EditorBuf.Line(lineIdx))
				if end <= start {
					end = start + 1
				}
				st.EditorState.SetDiagnostics(st.EditorBuf.Version(), []editor.Diagnostic{{
					Start:    start,
					End:      end,
					Severity: editor.SeverityError,
					Message:  err.Error(),
				}})
				st.EditorState.Select(start, end)
			}
		}
		c.AddToast(ui.Toast{
			Title:       "保存失败",
			Description: err.Error(),
			Type:        "error",
			Timeout:     6 * time.Second,
		})
		return
	}
	st.EditorState.SetDiagnostics(st.EditorBuf.Version(), nil)
	st.loadedConfigContent = content
	st.EditorBuf.MarkSaved()
	st.EditorState.Refresh()
	st.ConfigDirtyTick.Update(func(v int) int { return v + 1 })
	st.appendLog("save "+path, fmt.Sprintf("写入 %d 字节", len(content)), false)
	st.ConfigSavedNotice.Set(true)
	c.After(2500*time.Millisecond, func() { st.ConfigSavedNotice.Set(false) })
	st.RefreshAll(c)
}

// ReloadCurrentConfig discards local edits and reloads the currently selected config from disk.
func (st *State) ReloadCurrentConfig(c *ui.Context) {
	path := st.SelectedConfig.Peek()
	if path == "" {
		return
	}
	st.openConfigUnchecked(path)
	if st.ConfigReadErr.Peek() == "" {
		c.Toast("已重新加载 " + filepath.Base(path))
	}
}

// CreateProjectConfig creates mise.toml in the current working directory and opens it.
func (st *State) CreateProjectConfig(c *ui.Context) {
	workDir := st.WorkDir.Peek()
	path, err := mise.CreateProjectConfig(workDir)
	if err != nil {
		c.AddToast(ui.Toast{
			Title:       "创建 mise.toml 失败",
			Description: err.Error(),
			Type:        "error",
		})
		return
	}
	c.Toast("已打开 " + ShortPath(path))
	st.OpenConfig(c, path)
	st.RefreshAll(c)
}

// updateWatchedConfigs records current file modification times so external edits trigger auto-refresh.
func (st *State) updateWatchedConfigs(workDir string, configs []mise.ConfigFile) {
	paths := make([]string, 0, len(configs)+1)
	seen := map[string]bool{}
	for _, cfg := range configs {
		if !seen[cfg.Path] {
			seen[cfg.Path] = true
			paths = append(paths, cfg.Path)
		}
	}
	localToml := filepath.Join(workDir, "mise.toml")
	if !seen[localToml] {
		paths = append(paths, localToml)
	}

	mtimes := make(map[string]int64, len(paths))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil {
			mtimes[p] = info.ModTime().UnixNano()
		} else {
			mtimes[p] = -1
		}
	}

	st.watchMu.Lock()
	st.watchedPaths = paths
	st.watchedMtimes = mtimes
	st.watchMu.Unlock()
}

// StartConfigWatcher polls loaded config file mtimes every 2s and refreshes when changed externally.
func (st *State) StartConfigWatcher(c *ui.Context) func() {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				st.watchMu.Lock()
				paths := slices.Clone(st.watchedPaths)
				prev := make(map[string]int64, len(st.watchedMtimes))
				for k, v := range st.watchedMtimes {
					prev[k] = v
				}
				st.watchMu.Unlock()

				if len(paths) == 0 {
					continue
				}
				changed := false
				next := make(map[string]int64, len(paths))
				for _, p := range paths {
					var mt int64 = -1
					if info, err := os.Stat(p); err == nil {
						mt = info.ModTime().UnixNano()
					}
					next[p] = mt
					if old, ok := prev[p]; ok && old != mt {
						changed = true
					}
				}
				if changed {
					c.Post(func() {
						// Only commit the new snapshot when we actually trigger RefreshAll;
						// if busy/loading, keep old snapshot so the next tick retries.
						if st.BusyMessage.Peek() == "" && !st.Loading.Peek() {
							st.watchMu.Lock()
							st.watchedMtimes = next
							st.watchMu.Unlock()
							st.RefreshAll(c)
						}
					})
				}
			}
		}
	}()
	return func() { close(stop) }
}

// ShortPath replaces the user's home directory prefix with `~`.
func ShortPath(p string) string {
	if p == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" && strings.HasPrefix(p, home) {
		rest := strings.TrimPrefix(p, home)
		if rest == "" {
			return "~"
		}
		return "~" + rest
	}
	return p
}

// IsSecretKey returns true if an environment variable key looks sensitive.
func IsSecretKey(key string) bool {
	u := strings.ToUpper(key)
	for _, kw := range []string{"SECRET", "TOKEN", "PASSWORD", "PASSWD", "API_KEY", "APIKEY", "PRIVATE_KEY", "CREDENTIAL", "AUTH"} {
		if strings.Contains(u, kw) {
			return true
		}
	}
	return false
}
