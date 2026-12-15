package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"misegui/internal/mise"
)

// View returns the root view function for mygo.WindowOptions.Content.
func View(st *State) func() {
	return func() {
		c := ui.Current()

		// Apply persisted theme and keep theme / active page persisted on change
		st.ApplyTheme(c, st.ThemeMode.Peek())
		ui.Watch(st.ThemeMode.Get, func(mode, _ int) {
			st.ApplyTheme(c, mode)
			go st.PersistNow()
		})
		ui.Watch(st.Page.Get, func(_, _ string) {
			go st.PersistNow()
		})
		ui.Watch(st.CheckUpdateOnLaunch.Get, func(_, _ bool) {
			go st.PersistNow()
		})

		// Global keyboard shortcuts
		ui.Shortcut(ui.Cmd, ui.Key1, func() { st.Page.Set(PageTools) })
		ui.Shortcut(ui.Cmd, ui.Key2, func() { st.Page.Set(PageConfig) })
		ui.Shortcut(ui.Cmd, ui.Key3, func() { st.Page.Set(PageEnv) })
		ui.Shortcut(ui.Cmd, ui.Key4, func() { st.Page.Set(PageDoctor) })
		ui.Shortcut(ui.Cmd, ui.Key5, func() { st.Page.Set(PagePython) })
		ui.Shortcut(ui.Cmd, ui.KeyComma, func() { st.Page.Set(PageSettings) })
		ui.Shortcut(ui.Cmd, ui.KeyK, func() { st.CommandPalette.Open.Set(true) })
		ui.Shortcut(ui.Cmd, ui.KeyF, func() {
			switch st.Page.Peek() {
			case PageTools:
				st.ToolsSearchRef.Focus()
			case PageEnv:
				st.EnvSearchRef.Focus()
			case PagePython:
				if st.Python.SubTab.Peek() == 1 {
					st.Python.ScanSearchRef.Focus()
				} else {
					st.Python.PkgSearchRef.Focus()
				}
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyR, func() {
			st.RefreshAll(c)
			if st.Page.Peek() == PageDoctor {
				st.RunDoctor(c)
			}
			if st.Page.Peek() == PagePython {
				st.Python.LoadProject(c, st)
			}
			if st.Page.Peek() == PageSettings {
				st.LoadSettings(c)
			}
		})
		ui.Shortcut(ui.Cmd, ui.KeyS, func() {
			if st.Page.Peek() == PageConfig {
				st.SaveCurrentConfig(c)
			}
		})

		// Initial async load & external config file watcher
		st.LoadVersion(c)
		st.RefreshAll(c)
		if st.CheckUpdateOnLaunch.Peek() {
			st.CheckMiseUpdate(c)
		}
		ui.OnCleanup(st.StartConfigWatcher(c))

		ui.Row().
			Style(
				rootRow,
				s.When(st.FileDragHover, s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))),
			).
			OnFileDragOver(func(in bool) { st.FileDragHover.Set(in) }).
			OnFileDrop(func(paths []string) {
				st.FileDragHover.Set(false)
				st.HandleDroppedPaths(c, paths)
			}).
			Children(func() {
				sidebarPanel(st)

				ui.Column().Style(mainCol).Children(func() {
					headerBar(st)

					// Active page body
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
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

		// Modal dialogs & command palette
		appCommandPalette(st)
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
		activityLogDialog(st)
	}
}

func appCommandPalette(st *State) {
	c := ui.Current()

	items := ui.NewMemoFunc(func() []command.Item {
		outdated := st.OutdatedCnt.Get()
		recents := st.RecentDirs.Get()

		list := []command.Item{
			{ID: "page:tools", Title: "切换到：工具与版本", Keywords: "tools versions gongju", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key1}},
			{ID: "page:config", Title: "切换到：配置 mise.toml", Keywords: "config toml peizhi", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key2}},
			{ID: "page:env", Title: "切换到：环境变量", Keywords: "env environment huanjing", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key3}},
			{ID: "page:doctor", Title: "切换到：健康检查 (mise doctor)", Keywords: "doctor health jiankang", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key4}},
			{ID: "page:python", Title: "切换到：Python 环境 (uv / .venv)", Keywords: "python uv venv pip lock", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.Key5}},
			{ID: "page:settings", Title: "切换到：设置 (GOBIN / mise settings)", Keywords: "settings preferences gobin go shezhi", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyComma}},
			{ID: "action:scan-python", Title: "扫描所有 Python 项目 (.venv 健康总览)", Keywords: "python uv scan venv"},
			{ID: "action:install", Title: "安装新工具或版本…", Keywords: "install add anzhuang"},
			{ID: "action:upgrade-all", Title: fmt.Sprintf("升级全部可更新工具 (%d)", outdated), Keywords: "upgrade update shengji", Disabled: outdated == 0 || st.BusyMessage.Get() != ""},
			{ID: "action:choose-dir", Title: "切换项目目录…", Keywords: "folder directory open mulu"},
			{ID: "action:create-toml", Title: "创建当前项目 mise.toml", Keywords: "create toml new"},
			{ID: "action:refresh", Title: "刷新当前目录状态", Keywords: "refresh reload shuaxin", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyR}},
			{ID: "action:run-doctor", Title: "运行 mise doctor 诊断", Keywords: "doctor check"},
			{ID: "action:logs", Title: "打开命令执行日志", Keywords: "log output rizhi"},
			{ID: "theme:system", Title: "外观主题：跟随系统", Keywords: "theme dark light system zhuti"},
			{ID: "theme:light", Title: "外观主题：浅色模式", Keywords: "theme light qianse"},
			{ID: "theme:dark", Title: "外观主题：深色模式", Keywords: "theme dark shense"},
		}
		for _, dir := range recents {
			list = append(list, command.Item{
				ID:       "dir:" + dir,
				Title:    "切换目录：" + ShortPath(dir),
				Keywords: "recent folder dir " + dir,
			})
		}
		return list
	}, nil)

	command.Palette(st.CommandPalette, items, func(id string) {
		switch {
		case id == "page:tools":
			st.Page.Set(PageTools)
		case id == "page:config":
			st.Page.Set(PageConfig)
		case id == "page:env":
			st.Page.Set(PageEnv)
		case id == "page:doctor":
			st.Page.Set(PageDoctor)
		case id == "page:python":
			st.Page.Set(PagePython)
		case id == "page:settings":
			st.Page.Set(PageSettings)
		case id == "action:scan-python":
			st.Page.Set(PagePython)
			st.Python.SubTab.Set(1)
			st.Python.StartScan(c)
		case id == "action:install":
			st.Page.Set(PageTools)
			st.InstallTool.Set("")
			st.InstallVersion.Set("latest")
			st.RemoteVersions.Set(nil)
			st.RemoteForTool.Set("")
			st.InstallOpen.Set(true)
			st.LoadRegistry(c)
		case id == "action:upgrade-all":
			st.RunMutation(c, "升级全部工具", func(ctx context.Context, wd string, onLine func(string)) (string, error) {
				return st.Client.Upgrade(ctx, wd, "", onLine)
			})
		case id == "action:choose-dir":
			st.ChooseWorkDir(c)
		case id == "action:create-toml":
			st.Page.Set(PageConfig)
			st.CreateProjectConfig(c)
		case id == "action:refresh":
			st.RefreshAll(c)
			if st.Page.Peek() == PageDoctor {
				st.RunDoctor(c)
			}
		case id == "action:run-doctor":
			st.Page.Set(PageDoctor)
			st.RunDoctor(c)
		case id == "action:logs":
			st.LogOpen.Set(true)
		case id == "theme:system":
			st.ThemeMode.Set(0)
		case id == "theme:light":
			st.ThemeMode.Set(1)
		case id == "theme:dark":
			st.ThemeMode.Set(2)
		case strings.HasPrefix(id, "dir:"):
			st.SetWorkDir(c, strings.TrimPrefix(id, "dir:"))
		}
	})
}

func errorBanner(st *State, errSig *ui.Signal[string]) {
	c := ui.Current()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(10, 20),
		s.Background(dangerBg),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		ui.Text(errSig).Style(s.FontSize(12), s.TextColor(dangerFg), s.Grow(1))
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Show(func() bool { return mise.IsUntrustedError(errSig.Get()) }, func() {
				ui.PrimaryButton("信任此配置 (mise trust)").Style(compactBtn).Disabled(func() bool {
					return st.BusyMessage.Get() != ""
				}).OnClick(func() {
					st.TrustCurrentDir(c)
				})
			})
			ui.Button("重试").Style(compactBtn).OnClick(func() { st.RefreshAll(c) })
		})
	})
}

func discardAlertDialog(st *State) {
	ui.AlertDialog(
		st.ConfirmDiscard,
		"当前配置文件有未保存的修改",
		"切换目录或配置文件将放弃尚未保存的编辑，是否继续？",
		ui.AlertButton{Label: "留在当前文件"},
		ui.AlertButton{
			Label:       "放弃修改并切换",
			Destructive: true,
			OnClick: func() {
				st.ConfirmDiscardAction()
			},
		},
	)
}

func overwriteAlertDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmOverwrite,
		"文件已被外部修改",
		"该配置文件在打开后被外部程序（如终端 mise use）修改过。继续保存将覆盖外部变更。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "重新加载外部版本",
			OnClick: func() {
				st.ReloadCurrentConfig(c)
			},
		},
		ui.AlertButton{
			Label:       "强制覆盖保存",
			Destructive: true,
			OnClick: func() {
				st.ForceSaveCurrentConfig(c)
			},
		},
	)
}

func batchUninstallAlertDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmBatchUninstall,
		func() string {
			return fmt.Sprintf("确认批量卸载所选 %d 个工具？", st.SelectedTools.Len())
		},
		"此操作将卸载所选工具的所有本地已安装版本，可随时重新安装。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认批量卸载",
			Destructive: true,
			OnClick: func() {
				st.BatchUninstallSelected(c)
			},
		},
	)
}

func shortMiseVersion(raw string) string {
	raw = strings.TrimSpace(raw)
	if idx := strings.IndexByte(raw, '('); idx > 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	fields := strings.Fields(raw)
	if len(fields) >= 2 {
		return "v" + fields[0] + " · " + fields[1]
	}
	if len(fields) == 1 && len(fields[0]) > 0 && fields[0][0] >= '0' && fields[0][0] <= '9' {
		return "v" + fields[0]
	}
	return raw
}

func sidebarNavItem(st *State, pageID, iconText string, iconColor s.Color, title, tip string, badge func()) {
	isActive := func() bool { return st.Page.Get() == pageID }

	ui.Row().
		Style(
			navRowStyle,
			s.When(isActive, navRowSelected),
		).
		Tooltip(tip).
		OnClick(func() { st.Page.Set(pageID) }).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Grow(1), s.MinWidth(0)).Children(func() {
				// Colored rounded icon tile
				ui.Box().Style(
					s.Width(22),
					s.Height(22),
					s.Radius(6),
					s.Background(iconColor),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Text(iconText).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
				})
				ui.Text(title).Style(
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.SingleLine(true),
					s.When(isActive, s.TextColor(s.Palette.AccentText)),
				)
			})
			if badge != nil {
				badge()
			}
		})
}

func sidebarPanel(st *State) {
	c := ui.Current()

	ui.Column().Style(sidebarCol).Children(func() {
		// Top section: Workspace
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 12, 10, 12), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 4), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("工作区").Style(sectionHeading)
				ui.Button("~").Tooltip("切换到主目录").Style(s.Padding(1, 6), s.Radius(6), s.FontSize(11)).OnClick(func() {
					if home, err := os.UserHomeDir(); err == nil && home != "" {
						st.SetWorkDir(c, home)
					}
				})
			})

			dirMenu := func(m *ui.Menu) {
				curDir := filepath.Clean(st.WorkDir.Peek())
				recents := st.RecentDirs.Peek()
				if len(recents) > 0 {
					for _, d := range recents {
						dir := filepath.Clean(d)
						name := filepath.Base(dir)
						if name == "" || name == "/" {
							name = dir
						}
						if home, err := os.UserHomeDir(); err == nil && home != "" && dir == filepath.Clean(home) {
							name = "主目录 (~)"
						}
						isCur := dir == curDir
						exists := isValidDir(dir)
						if !exists {
							m.Item(name + "（不存在）").
								Subtitle(MiddleTruncatePath(dir, 42) + " · 点击移除").
								OnClick(func() {
									st.RemoveRecentDir(dir)
									c.Toast("已移除不存在的目录: " + name)
								})
							continue
						}
						m.Item(name).
							Subtitle(MiddleTruncatePath(dir, 48)).
							Checked(isCur).
							Disabled(isCur).
							OnClick(func() {
								st.SetWorkDir(c, dir)
							})
					}
					m.Separator()
				}
				m.Item("选择其他目录…").OnClick(func() {
					st.ChooseWorkDir(c)
				})
				if len(recents) > 0 {
					m.Item("清除最近记录").Danger().OnClick(func() {
						st.ClearRecentDirs()
						c.Toast("已清除最近目录记录")
					})
				}
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(10, 11),
				s.Gap(6),
				s.Radius(10),
				s.Background(cardBg),
				s.BorderWidth(1),
				s.BorderColor(cardBorderCol),
			).Children(func() {
				ui.Text(func() string {
					wd := st.WorkDir.Get()
					if home, err := os.UserHomeDir(); err == nil && home != "" && filepath.Clean(wd) == filepath.Clean(home) {
						return "主目录"
					}
					base := filepath.Base(wd)
					if base == "" || base == "/" {
						return wd
					}
					return base
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))

				// Show ~/ shortened path (middle-truncated when long) so screenshots never expose local username
				ui.Text(func() string {
					return MiddleTruncatePath(ShortPath(st.WorkDir.Get()), 26)
				}).Tooltip(func() string {
					return ShortPath(st.WorkDir.Get())
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))

				ui.Button("切换目录 ▾").
					Tooltip("切换最近目录或选择其他文件夹（也支持从 Finder 拖入）").
					Style(s.Width(s.Fill), compactBtn).
					PopoverMenuButton(dirMenu)
			})
		})

		// Middle section: Navigation
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(6, 12), s.Gap(4)).Children(func() {
			ui.Text("管理").Style(sectionHeading, s.Padding(4, 6, 4, 6))

			sidebarNavItem(st, PageTools, "T", navBlue, "工具与版本", "工具与版本 (⌘1)", func() {
				ui.Show(func() bool { return st.OutdatedCnt.Get() > 0 }, func() {
					ui.Badge(func() string { return fmt.Sprintf("↑%d", st.OutdatedCnt.Get()) }).Style(pillWarn)
				}, func() {
					ui.Show(func() bool { return len(st.Tools.Get()) > 0 }, func() {
						ui.Badge(func() string { return fmt.Sprint(len(st.Tools.Get())) })
					})
				})
			})

			sidebarNavItem(st, PageConfig, "{}", navPurple, "配置 mise.toml", "配置 mise.toml (⌘2)", func() {
				ui.Show(func() bool { return len(st.Configs.Get()) > 0 }, func() {
					ui.Badge(func() string { return fmt.Sprint(len(st.Configs.Get())) })
				})
			})

			sidebarNavItem(st, PageEnv, "$", navCyan, "环境变量", "环境变量 (⌘3)", func() {
				ui.Show(func() bool { return len(st.EnvVars.Get()) > 0 }, func() {
					ui.Badge(func() string { return fmt.Sprint(len(st.EnvVars.Get())) })
				})
			})

			sidebarNavItem(st, PageDoctor, "✓", navGreen, "健康检查", "健康检查 (⌘4)", func() {
				ui.Show(func() bool {
					rep := st.DoctorReport.Get()
					return len(rep.Problems)+len(rep.Warnings) > 0
				}, func() {
					ui.Badge(func() string {
						rep := st.DoctorReport.Get()
						return fmt.Sprint(len(rep.Problems) + len(rep.Warnings))
					}).Style(s.Background(s.Palette.Danger), s.TextColor(s.Palette.AccentText))
				})
			})

			sidebarNavItem(st, PagePython, "Py", navAmber, "Python 环境", "Python 环境 (⌘5)", func() {
				ui.Show(func() bool {
					return st.Python.IssueBadgeCnt.Get() > 0
				}, func() {
					ui.Badge(func() string {
						return fmt.Sprint(st.Python.IssueBadgeCnt.Get())
					}).Style(pillWarn)
				})
			})
		})

		// Bottom fixed footer: Appearance + Settings + mise version
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(10, 12, 12, 12),
			s.Gap(8),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(hairlineCol),
		).Children(func() {
			sidebarNavItem(st, PageSettings, "⚙", navSlate, "设置", "设置 (⌘,)", nil)

			ui.Segmented(st.ThemeMode, "自动", "浅色", "深色").FillEqually().Label("外观主题")

			ui.Row().Style(s.Width(s.Fill), s.Padding(2, 4, 0, 4), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("mise").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string {
					return shortMiseVersion(st.MiseVersion.Get())
				}).Tooltip(st.MiseVersion).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
	})
}

func headerBar(st *State) {
	c := ui.Current()

	ui.Row().Style(topBar).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(func() string {
				switch st.Page.Get() {
				case PageConfig:
					return "配置 mise.toml"
				case PageEnv:
					return "环境变量"
				case PageDoctor:
					return "健康检查"
				case PagePython:
					return "Python 环境"
				case PageSettings:
					return "设置"
				default:
					return "工具与版本"
				}
			}).Style(titleText)

			ui.Text(func() string {
				return ShortPath(st.WorkDir.Get())
			}).Style(mutedText, s.SingleLine(true))
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("⌘K 命令").Tooltip("打开命令面板 (⌘K)").Style(s.Padding(5, 12), s.Radius(999), s.FontSize(12)).OnClick(func() {
				st.CommandPalette.Open.Set(true)
			})

			ui.Button(func() string {
				n := len(st.Logs.Get())
				if n > 0 {
					return fmt.Sprintf("日志 (%d)", n)
				}
				return "日志"
			}).Tooltip("查看命令执行日志").Style(compactBtn).OnClick(func() {
				st.LogOpen.Set(true)
			})

			ui.Button("刷新").Tooltip("刷新当前目录状态 (⌘R)").Style(compactBtn).Disabled(func() bool {
				return st.Loading.Get()
			}).OnClick(func() {
				st.RefreshAll(c)
				if st.Page.Peek() == PageDoctor {
					st.RunDoctor(c)
				}
				if st.Page.Peek() == PagePython {
					st.Python.LoadProject(c, st)
				}
				if st.Page.Peek() == PageSettings {
					st.LoadSettings(c)
				}
			})
		})
	})
}

func bottomStatusBar(st *State) {
	c := ui.Current()
	ui.Row().Style(statusBar).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Show(func() bool { return st.BusyMessage.Get() != "" || st.Loading.Get() }, func() {
				ui.Spinner().Label("执行中")
			})

			ui.Text(func() string {
				if msg := st.BusyMessage.Get(); msg != "" {
					sec := st.BusyElapsedSec.Get()
					elapsed := fmt.Sprintf("%02d:%02d", sec/60, sec%60)
					if live := st.LiveOutput.Get(); live != "" {
						return fmt.Sprintf("正在执行 (%s): %s · %s", elapsed, msg, live)
					}
					return fmt.Sprintf("正在执行 (%s): %s…", elapsed, msg)
				}
				if st.Loading.Get() {
					return "正在刷新 mise 状态…"
				}
				total := len(st.Tools.Get())
				active := st.ActiveCnt.Get()
				outdated := st.OutdatedCnt.Get()
				if outdated > 0 {
					return fmt.Sprintf("就绪 · %d 个工具（%d 已激活，%d 可更新）", total, active, outdated)
				}
				return fmt.Sprintf("就绪 · %d 个工具（%d 已激活）", total, active)
			}).Style(mutedText, s.SingleLine(true))
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return st.BusyMessage.Get() != "" }, func() {
				ui.Button("查看进度").Style(s.Padding(2, 8), s.FontSize(11)).OnClick(func() {
					st.LogOpen.Set(true)
				})
				ui.Button("取消").Style(s.Padding(2, 8), s.FontSize(11), s.TextColor(s.Palette.Danger)).OnClick(func() {
					st.CancelMutation(c)
				})
			})
		})
	})
}

func activityLogDialog(st *State) {
	ui.Dialog(st.LogOpen, func(panel ui.Element) {
		panel.Label("命令日志").Style(s.Width(620), s.MaxHeight(520), s.Padding(20), s.Gap(12), s.Radius(12))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("命令执行日志").Style(s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("清空").Style(compactBtn).OnClick(func() {
					st.Logs.Set(nil)
				})
				ui.Button("关闭").Style(compactBtn).OnClick(func() {
					st.LogOpen.Set(false)
				})
			})
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Height(380), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return len(st.Logs.Get()) == 0 }, func() {
				ui.Text("暂无命令执行记录。").Style(mutedText)
			}, func() {
				ui.For(st.Logs, func(e LogEntry) int { return e.ID }, func(e LogEntry) {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(10, 12),
						s.Gap(4),
						s.Radius(8),
						s.Background(s.Palette.Surface),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(e.Command).Style(monoText, s.FontWeight(s.Semibold))
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								if e.Running {
									ui.Text("运行中").Style(pillAccent)
								} else if e.Failed {
									ui.Text("失败").Style(pillDanger)
								} else {
									ui.Text("成功").Style(pillSuccess)
								}
								ui.Text(e.Time).Style(mutedText)
							})
						})
						if e.Output != "" {
							ui.Text(e.Output).Style(monoText, s.TextColor(s.Palette.TextMuted))
						}
					})
				})
			})
		})
	})
}
