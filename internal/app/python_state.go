package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
	"misegui/internal/uv"
)

const uvMutationTimeout = 30 * time.Minute

// PythonState owns all reactive state and async orchestration for the Python / uv page.
type PythonState struct {
	Client *uv.Client

	// Sub-tab: 0 = 当前工作区, 1 = 扫描总览
	SubTab *ui.Signal[int]

	// uv CLI availability & version
	UVAvailable *ui.Signal[bool]
	UVBinary    *ui.Signal[string]
	UVVersion   *ui.Signal[string]

	// Current workspace project state (P0)
	Loaded         *ui.Signal[bool]
	Loading        *ui.Signal[bool]
	Project        *ui.Signal[uv.ProjectInfo]
	LockOutdated   *ui.Signal[bool]
	LockDetail     *ui.Signal[string]
	Packages       *ui.Signal[[]uv.Package]
	PackagesLoaded *ui.Signal[bool]
	PackagesErr    *ui.Signal[string]
	PkgQuery       *ui.Signal[string]
	PkgSearchRef   ui.Element
	DepIssues      *ui.Signal[[]string]
	UVVenvAuto     *ui.Signal[mise.UVVenvAutoSetting]
	MissingPyHint  *ui.Signal[string]

	// Lazy .venv size calculation
	VenvSizeBytes   *ui.Signal[int64] // -1 = not computed
	VenvSizeLoading *ui.Signal[bool]

	// Confirmation dialogs
	ConfirmDeleteVenv  *ui.Signal[bool]
	ConfirmRebuildVenv *ui.Signal[bool]
	ConfirmGenLockSync *ui.Signal[bool]
	ConfirmReqInstall  *ui.Signal[bool]
	ConfirmEnableAuto  *ui.Signal[bool]

	// Scan overview state (P1)
	ScanRoots     *ui.Signal[[]string]
	Scanning      *ui.Signal[bool]
	Scanned       *ui.Signal[bool]
	ScanProjects  *ui.Signal[[]uv.ProjectInfo]
	ScanTruncated *ui.Signal[bool]
	ScanQuery     *ui.Signal[string]
	ScanFilter    *ui.Signal[int] // 0=全部, 1=无环境, 2=已失效, 3=健康
	ScanSearchRef ui.Element
	IssueBadgeCnt *ui.Memo[int]

	// Independent concurrency guards (never shared with State.refreshGen)
	loadGen    uint64
	loadCancel context.CancelFunc
	sizeGen    uint64
	sizeCancel context.CancelFunc
	scanGen    uint64
	scanCancel context.CancelFunc
}

// NewPythonState creates an isolated PythonState with persisted or default scan roots.
func NewPythonState(persistedRoots []string, fallbackDir string) *PythonState {
	client := uv.NewClient()

	roots := make([]string, 0, len(persistedRoots)+1)
	for _, r := range persistedRoots {
		if isValidDir(r) {
			clean := filepath.Clean(r)
			if !slices.Contains(roots, clean) {
				roots = append(roots, clean)
			}
		}
	}
	if len(roots) == 0 {
		home, _ := os.UserHomeDir()
		devDir := filepath.Join(home, "Developer")
		if home != "" && isValidDir(devDir) {
			roots = append(roots, devDir)
		} else if isValidDir(fallbackDir) {
			roots = append(roots, filepath.Clean(fallbackDir))
		}
	}

	ps := &PythonState{
		Client:             client,
		SubTab:             ui.NewSignal(0),
		UVAvailable:        ui.NewSignal(client.Available()),
		UVBinary:           ui.NewSignal(client.Binary),
		UVVersion:          ui.NewSignal(""),
		Loaded:             ui.NewSignal(false),
		Loading:            ui.NewSignal(false),
		Project:            ui.NewSignalFunc(uv.ProjectInfo{Type: uv.TypeNone}, nil),
		LockOutdated:       ui.NewSignal(false),
		LockDetail:         ui.NewSignal(""),
		Packages:           ui.NewSignalFunc([]uv.Package(nil), nil),
		PackagesLoaded:     ui.NewSignal(false),
		PackagesErr:        ui.NewSignal(""),
		PkgQuery:           ui.NewSignal(""),
		DepIssues:          ui.NewSignalFunc([]string(nil), slices.Equal),
		UVVenvAuto:         ui.NewSignalFunc(mise.UVVenvAutoSetting{}, nil),
		MissingPyHint:      ui.NewSignal(""),
		VenvSizeBytes:      ui.NewSignal[int64](-1),
		VenvSizeLoading:    ui.NewSignal(false),
		ConfirmDeleteVenv:  ui.NewSignal(false),
		ConfirmRebuildVenv: ui.NewSignal(false),
		ConfirmGenLockSync: ui.NewSignal(false),
		ConfirmReqInstall:  ui.NewSignal(false),
		ConfirmEnableAuto:  ui.NewSignal(false),
		ScanRoots:          ui.NewSignalFunc(roots, slices.Equal),
		Scanning:           ui.NewSignal(false),
		Scanned:            ui.NewSignal(false),
		ScanProjects:       ui.NewSignalFunc([]uv.ProjectInfo(nil), nil),
		ScanTruncated:      ui.NewSignal(false),
		ScanQuery:          ui.NewSignal(""),
		ScanFilter:         ui.NewSignal(0),
	}

	ps.IssueBadgeCnt = ui.NewMemo(func() int {
		n := 0
		for _, p := range ps.ScanProjects.Get() {
			if p.Venv.Status == uv.VenvBroken || p.Venv.Status == uv.VenvMissing {
				n++
			}
		}
		return n
	})

	return ps
}

// ResetProjectView clears cached current-project details and invalidates in-flight loads when switching WorkDir.
func (ps *PythonState) ResetProjectView() {
	if ps.loadCancel != nil {
		ps.loadCancel()
	}
	if ps.sizeCancel != nil {
		ps.sizeCancel()
	}
	ps.loadGen++
	ps.sizeGen++
	ps.Loading.Set(false)
	ps.Loaded.Set(false)
	ps.VenvSizeBytes.Set(-1)
	ps.VenvSizeLoading.Set(false)
	ps.Packages.Set(nil)
	ps.PackagesLoaded.Set(false)
	ps.PackagesErr.Set("")
	ps.DepIssues.Set(nil)
	ps.LockOutdated.Set(false)
	ps.LockDetail.Set("")
	ps.MissingPyHint.Set("")
}

// LoadProject inspects the current WorkDir and asynchronously queries uv packages, deps, lock, and mise uv_venv_auto.
func (ps *PythonState) LoadProject(c *ui.Context, st *State) {
	if ps.loadCancel != nil {
		ps.loadCancel()
	}
	if ps.sizeCancel != nil {
		ps.sizeCancel()
	}
	ps.loadGen++
	gen := ps.loadGen
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	ps.loadCancel = cancel

	workDir := st.WorkDir.Peek()
	ps.Loading.Set(true)
	ps.PackagesErr.Set("")
	ps.VenvSizeBytes.Set(-1)
	ps.VenvSizeLoading.Set(false)

	go func() {
		defer cancel()
		bin := ps.Client.RefreshBinary()
		avail := bin != ""
		ver := ""
		if avail {
			ver, _ = ps.Client.Version(ctx)
		}

		info := uv.InspectProject(workDir)
		autoSetting, _ := st.Client.GetUVVenvAuto(ctx, workDir)

		c.Post(func() {
			if gen != ps.loadGen {
				return
			}
			ps.UVAvailable.Set(avail)
			ps.UVBinary.Set(bin)
			ps.UVVersion.Set(ver)
			ps.Project.Set(info)
			ps.UVVenvAuto.Set(autoSetting)
			ps.Loaded.Set(true)
			ps.Loading.Set(false)
			if info.Venv.Status != uv.VenvHealthy {
				ps.Packages.Set(nil)
				ps.PackagesLoaded.Set(false)
				ps.DepIssues.Set(nil)
			}
		})

		if !avail {
			return
		}

		// Wait for all child read-only tasks before defer cancel() fires!
		var wg sync.WaitGroup

		if info.Type == uv.TypeUV {
			wg.Add(1)
			go func() {
				defer wg.Done()
				outdated, detail, err := ps.Client.CheckLock(ctx, workDir)
				if err != nil {
					return
				}
				c.Post(func() {
					if gen != ps.loadGen {
						return
					}
					ps.LockOutdated.Set(outdated)
					ps.LockDetail.Set(detail)
				})
			}()
		}

		if info.Venv.Status == uv.VenvHealthy {
			pyPath := info.Venv.PythonPath
			wg.Add(2)
			go func() {
				defer wg.Done()
				pkgs, err := ps.Client.ListPackages(ctx, workDir, pyPath)
				c.Post(func() {
					if gen != ps.loadGen {
						return
					}
					if err != nil {
						if !errors.Is(err, context.Canceled) {
							ps.PackagesErr.Set(err.Error())
						}
						return
					}
					ps.Packages.Set(pkgs)
					ps.PackagesLoaded.Set(true)
				})
			}()

			go func() {
				defer wg.Done()
				issues, err := ps.Client.CheckDependencies(ctx, workDir, pyPath)
				if err != nil {
					return
				}
				c.Post(func() {
					if gen != ps.loadGen {
						return
					}
					ps.DepIssues.Set(issues)
				})
			}()
		}

		wg.Wait()
	}()
}

// ComputeVenvSize lazily calculates the logical size of .venv without following symlinks.
func (ps *PythonState) ComputeVenvSize(c *ui.Context) {
	venvPath := ps.Project.Peek().Venv.Path
	if venvPath == "" {
		return
	}
	if ps.sizeCancel != nil {
		ps.sizeCancel()
	}
	ps.sizeGen++
	gen := ps.sizeGen
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	ps.sizeCancel = cancel

	ps.VenvSizeLoading.Set(true)
	go func() {
		defer cancel()
		sz, err := uv.CalculateVenvSize(ctx, venvPath)
		c.Post(func() {
			if gen != ps.sizeGen {
				return
			}
			ps.VenvSizeLoading.Set(false)
			if err == nil {
				ps.VenvSizeBytes.Set(sz)
			}
		})
	}()
}

// InstallUVViaMise installs uv globally using mise (`mise use -g uv@latest`), never via curl.
func (ps *PythonState) InstallUVViaMise(c *ui.Context, st *State) {
	st.RunMutationEx(
		c,
		"通过 mise 安装 uv",
		"mise use --global -- uv@latest",
		uvMutationTimeout,
		func() {
			st.RefreshAll(c)
			ps.LoadProject(c, st)
		},
		func(ctx context.Context, wd string, onLine func(string)) (string, error) {
			return st.Client.Install(ctx, wd, "uv@latest", mise.ScopeGlobal, onLine)
		},
	)
}

func (ps *PythonState) runUVAction(c *ui.Context, st *State, label, cmdDisplay string, fn func(ctx context.Context, wd string, onLine func(string)) (string, error)) {
	ps.MissingPyHint.Set("")
	st.RunMutationEx(
		c,
		label,
		cmdDisplay,
		uvMutationTimeout,
		func() {
			ps.LoadProject(c, st)
		},
		func(ctx context.Context, wd string, onLine func(string)) (string, error) {
			out, err := fn(ctx, wd, onLine)
			if err != nil && uv.IsMissingPythonError(out+"\n"+err.Error()) {
				c.Post(func() {
					ps.MissingPyHint.Set("需要的 Python 版本 mise 里没有，请前往「工具与版本」页安装对应的 python@x.y。")
				})
			}
			return out, err
		},
	)
}

// SyncProject runs `uv sync` (or `uv sync --locked`).
func (ps *PythonState) SyncProject(c *ui.Context, st *State, locked bool) {
	wd := st.WorkDir.Peek()
	label := "同步 Python 依赖 (uv sync)"
	if locked {
		label = "按锁文件同步依赖 (uv sync --locked)"
	}
	cmdStr := uv.FormatCommand(uv.SyncArgs(wd, locked)...)
	ps.runUVAction(c, st, label, cmdStr, func(ctx context.Context, dir string, onLine func(string)) (string, error) {
		return ps.Client.Sync(ctx, dir, locked, onLine)
	})
}

// CreateVenv runs `uv venv --no-managed-python --no-python-downloads` in WorkDir.
func (ps *PythonState) CreateVenv(c *ui.Context, st *State) {
	cmdStr := uv.FormatCommand(uv.CreateVenvArgs()...)
	ps.runUVAction(c, st, "创建虚拟环境 (.venv)", cmdStr, func(ctx context.Context, dir string, onLine func(string)) (string, error) {
		return ps.Client.CreateVenv(ctx, dir, onLine)
	})
}

// InstallRequirements creates .venv (if needed) and runs `uv pip install -r requirements.txt`.
func (ps *PythonState) InstallRequirements(c *ui.Context, st *State) {
	wd := st.WorkDir.Peek()
	cmdStr := "uv venv && uv pip install -r " + filepath.Join(wd, "requirements.txt")
	ps.runUVAction(c, st, "创建环境并安装 requirements.txt", cmdStr, func(ctx context.Context, dir string, onLine func(string)) (string, error) {
		return ps.Client.InstallRequirements(ctx, dir, onLine)
	})
}

// DeleteVenv safely removes <WorkDir>/.venv without following symlinks.
func (ps *PythonState) DeleteVenv(c *ui.Context, st *State) {
	wd := st.WorkDir.Peek()
	cmdStr := "rm -rf " + filepath.Join(wd, ".venv")
	ps.runUVAction(c, st, "删除虚拟环境 (.venv)", cmdStr, func(_ context.Context, dir string, _ func(string)) (string, error) {
		if err := uv.RemoveVenv(dir); err != nil {
			return "", err
		}
		return "已删除 " + filepath.Join(dir, ".venv"), nil
	})
}

// RebuildVenv removes and recreates/syncs .venv in a single mutation.
func (ps *PythonState) RebuildVenv(c *ui.Context, st *State) {
	projType := ps.Project.Peek().Type
	wd := st.WorkDir.Peek()
	cmdStr := fmt.Sprintf("rebuild .venv (%s) in %s", projType, wd)
	ps.runUVAction(c, st, "重建虚拟环境 (.venv)", cmdStr, func(ctx context.Context, dir string, onLine func(string)) (string, error) {
		return ps.Client.RebuildVenv(ctx, dir, projType, onLine)
	})
}

// EnableUVVenvAutoLocal runs `mise settings set --local python.uv_venv_auto "create|source"`.
func (ps *PythonState) EnableUVVenvAutoLocal(c *ui.Context, st *State) {
	cmdStr := "mise " + strings.Join(mise.UVVenvAutoLocalArgs(), " ")
	st.RunMutationEx(
		c,
		"开启项目自动激活 .venv (mise --local)",
		cmdStr,
		5*time.Minute,
		func() {
			st.RefreshAll(c)
			ps.LoadProject(c, st)
			c.AddToast(ui.Toast{
				Title:       "已写入项目 mise.toml",
				Description: "若尚未信任此项目配置，请点击「信任此配置 (mise trust)」使其生效。",
				Timeout:     6 * time.Second,
			})
		},
		func(ctx context.Context, wd string, onLine func(string)) (string, error) {
			return st.Client.SetUVVenvAutoLocal(ctx, wd, onLine)
		},
	)
}

// --- P1: Scan Overview ---

// AddScanRoot opens the native folder picker and adds a root directory to PythonScanRoots.
func (ps *PythonState) AddScanRoot(c *ui.Context, st *State) {
	cur := st.WorkDir.Peek()
	win := st.Win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       "添加 Python 项目扫描根目录",
			DefaultPath: cur,
			ButtonLabel: "添加根目录",
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		dir := filepath.Clean(paths[0])
		c.Post(func() {
			ps.ScanRoots.Update(func(prev []string) []string {
				if slices.Contains(prev, dir) {
					return prev
				}
				return append(slices.Clone(prev), dir)
			})
			go st.PersistNow()
			c.Toast("已添加扫描根目录: " + ShortPath(dir))
		})
	}()
}

// RemoveScanRoot removes a directory from PythonScanRoots and persists.
func (ps *PythonState) RemoveScanRoot(st *State, dir string) {
	clean := filepath.Clean(dir)
	ps.ScanRoots.Update(func(prev []string) []string {
		var out []string
		for _, r := range prev {
			if filepath.Clean(r) != clean {
				out = append(out, r)
			}
		}
		return out
	})
	go st.PersistNow()
}

// StartScan scans all configured PythonScanRoots incrementally with generation guard and cancellation.
func (ps *PythonState) StartScan(c *ui.Context) {
	if ps.scanCancel != nil {
		ps.scanCancel()
	}
	ps.scanGen++
	gen := ps.scanGen
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	ps.scanCancel = cancel

	roots := slices.Clone(ps.ScanRoots.Peek())
	ps.Scanning.Set(true)
	ps.ScanTruncated.Set(false)
	ps.ScanProjects.Set(nil)

	go func() {
		defer cancel()
		var accumulated []uv.ProjectInfo
		res, err := uv.ScanProjects(ctx, uv.ScanOptions{
			Roots:      roots,
			MaxDepth:   uv.DefaultScanMaxDepth,
			MaxResults: uv.DefaultScanMaxResults,
		}, func(batch []uv.ProjectInfo) {
			accumulated = append(accumulated, batch...)
			snap := slices.Clone(accumulated)
			uv.SortScannedProjects(snap)
			c.Post(func() {
				if gen != ps.scanGen {
					return
				}
				ps.ScanProjects.Set(snap)
			})
		})

		c.Post(func() {
			if gen != ps.scanGen {
				return
			}
			ps.Scanning.Set(false)
			ps.Scanned.Set(true)
			ps.ScanTruncated.Set(res.Truncated)
			ps.ScanProjects.Set(res.Projects)
			if errors.Is(err, context.Canceled) {
				c.Toast("已取消扫描")
			}
		})
	}()
}

// CancelScan cancels an in-progress directory scan.
func (ps *PythonState) CancelScan() {
	if ps.scanCancel != nil {
		ps.scanCancel()
	}
}
