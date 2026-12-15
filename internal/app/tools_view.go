package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

const (
	filterAll = iota
	filterActive
	filterOutdated
	filterMissing
)

func filterTools(tools []mise.ToolGroup, query string, mode int) []mise.ToolGroup {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" && mode == filterAll {
		return tools
	}
	out := make([]mise.ToolGroup, 0, len(tools))
	for _, g := range tools {
		if mode == filterActive && !g.HasActive || mode == filterOutdated && g.Outdated == nil || mode == filterMissing && !g.HasMissing {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Name), q) && !strings.Contains(strings.ToLower(toolDisplayName(g.Name)), q) &&
			!slices.ContainsFunc(g.Versions, func(v mise.ToolVersion) bool { return strings.Contains(strings.ToLower(v.Version), q) }) {
			continue
		}
		out = append(out, g)
	}
	return out
}

func toolsView(st *State) {
	c := ui.Current()
	busy := func() bool { return st.BusyMessage.Get() != "" }
	expanded := ui.NewSet[string]()
	descending := ui.NewSignal(false)
	filtered := ui.NewMemoFunc(func() []mise.ToolGroup {
		items := slices.Clone(st.FilteredTools.Get())
		desc := descending.Get()
		slices.SortStableFunc(items, func(a, b mise.ToolGroup) int {
			order := strings.Compare(strings.ToLower(toolDisplayName(a.Name)), strings.ToLower(toolDisplayName(b.Name)))
			if desc {
				return -order
			}
			return order
		})
		return items
	}, nil)
	visible := ui.NewMemoFunc(func() []string {
		names := make([]string, 0, len(filtered.Get()))
		for _, g := range filtered.Get() {
			names = append(names, g.Name)
		}
		return names
	}, slices.Equal)

	// Keep batch actions scoped to visible rows even after a background refresh.
	ui.WatchFunc(visible.Get, func(names, _ []string) {
		if st.SelectedTools.PeekLen() == 0 {
			return
		}
		var retained []string
		for _, name := range names {
			if st.SelectedTools.PeekHas(name) {
				retained = append(retained, name)
			}
		}
		st.SelectedTools.Replace(retained...)
	}, slices.Equal)
	ui.Watch(st.WorkDir.Get, func(_, _ string) { expanded.Clear() })
	ui.OnCleanup(func() { st.SelectedTools.Clear() })

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return st.ErrorMsg.Get() != "" }, func() { errorBanner(st, st.ErrorMsg) })
		ui.Row().Style(toolbar).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
				for i, title := range []string{"全部", "已激活", "可更新", "缺失"} {
					active := func() bool { return st.ToolFilter.Get() == i }
					ui.ButtonBase().Label(title).Style(s.Gap(6), s.Padding(7, 9), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(cardSubtleBg)), s.When(active, navRowSelected)).
						OnClick(func() { st.ToolFilter.Set(i) }).Children(func() {
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.When(active, s.TextColor(accentFg)))
						ui.Text(func() string {
							switch i {
							case filterActive:
								return fmt.Sprint(st.ActiveCnt.Get())
							case filterOutdated:
								return fmt.Sprint(st.OutdatedCnt.Get())
							case filterMissing:
								n := 0
								for _, g := range st.Tools.Get() {
									if g.HasMissing {
										n++
									}
								}
								return fmt.Sprint(n)
							default:
								return fmt.Sprint(len(st.Tools.Get()))
							}
						}).Style(sectionHeading, s.When(active, s.TextColor(accentFg)))
					})
				}
			})
			ui.SearchField(st.ToolQuery).Placeholder("搜索工具或版本  ⌘F").Label("搜索工具").Style(s.Width(228), s.MinWidth(130), s.Height(32), s.Radius(8), s.Background(cardBg)).Ref(&st.ToolsSearchRef)
		})
		ui.Show(func() bool { return st.SelectedTools.Len() > 0 }, func() {
			ui.Row().Style(toolbar).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("已选 %d 项", st.SelectedTools.Len()) }).Style(cardTitle, s.TextColor(accentFg))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("取消选择").Style(compactBtn).OnClick(func() { st.SelectedTools.Clear() })
					ui.Button("批量卸载").Style(dangerBtn).Disabled(busy).OnClick(func() { st.ConfirmBatchUninstall.Set(true) })
					ui.PrimaryButton("批量升级").Style(compactBtn).Disabled(busy).OnClick(func() { st.BatchUpgradeSelected(c) })
				})
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 24, 16, 24), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(filtered.Get()) > 0 }, func() {
				ui.Column().Style(cardStyle, s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(0)).Children(func() {
					toolTableHeader(st, visible, descending)
					scroll := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
					ui.WatchFunc(visible.Get, func(_, _ []string) { scroll.ScrollTo(0, 0) }, slices.Equal)
					scroll.Children(func() {
						ui.For(filtered, func(g mise.ToolGroup) string { return g.Name }, func(g mise.ToolGroup) {
							toolRow(st, g, expanded)
						})
					})
				})
			}, func() {
				ui.Column().Style(cardStyle, s.Padding(40, 24), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Dynamic(func() {
						switch {
						case st.Loading.Get() && len(st.Tools.Get()) == 0:
							ui.Spinner().Label("正在加载工具")
							ui.Text("正在加载工具列表…").Style(mutedText)
						case st.ErrorMsg.Get() != "":
							ui.Text("无法读取工具列表").Style(cardTitle)
						case st.ToolQuery.Get() != "" || st.ToolFilter.Get() != filterAll:
							ui.Text("没有匹配的工具").Style(cardTitle)
							ui.Button("清除筛选").OnClick(func() { st.ToolQuery.Set(""); st.ToolFilter.Set(filterAll) })
						default:
							ui.Icon(iconTools).Style(s.Width(36), s.Height(36), s.TextColor(accentFg))
							ui.Text("当前目录暂无工具").Style(cardTitle)
							ui.Text("安装运行时，或在项目中创建 mise.toml 管理工具版本。").Style(mutedText)
							ui.Row().Style(s.Gap(8)).Children(func() {
								ui.Button("创建 mise.toml").OnClick(func() { st.Page.Set(PageConfig); st.CreateProjectConfig(c) })
								ui.PrimaryButton("安装第一个工具").Disabled(busy).OnClick(func() { st.openInstall(c, "") })
							})
						}
					})
				})
			})
		})
	})
}

var (
	tableRow    = s.Of(s.Width(s.Fill), s.Padding(0, 16), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(hairlineCol))
	toolNameCol = s.Of(s.Grow(1.25), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(8))
	versionCol  = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(6))
	scopeCol    = s.Of(s.Width(62), s.Align(s.Center))
	statusCol   = s.Of(s.Width(86), s.Align(s.Center))
	actionCol   = s.Of(s.Width(94), s.Align(s.Center), s.Justify(s.End), s.Gap(6))
)

func toolTableHeader(st *State, visible *ui.Memo[[]string], descending *ui.Signal[bool]) {
	c := ui.Current()
	check := ui.NewSignal(ui.CheckOff)
	ui.Watch(func() ui.CheckState {
		if st.SelectedTools.Len() == 0 {
			return ui.CheckOff
		}
		if st.SelectedTools.Len() == len(visible.Get()) {
			return ui.CheckOn
		}
		return ui.CheckMixed
	}, func(v, _ ui.CheckState) { check.Set(v) })
	ui.Row().Style(tableRow, s.Height(40), s.Background(cardSubtleBg), s.Radius(10, 10, 0, 0)).Children(func() {
		ui.CheckboxState(check, "").Label("全选当前结果").Tooltip("全选当前结果").OnChange(func() {
			if check.Peek() == ui.CheckOn {
				st.SelectedTools.Replace(visible.Peek()...)
			} else {
				st.SelectedTools.Clear()
			}
		})
		ui.ButtonBase().Label("按工具名称排序").Style(toolNameCol, s.Justify(s.Start), s.Cursor(s.CursorPointer)).OnClick(func() { descending.Set(!descending.Peek()) }).Children(func() {
			ui.Text(func() string {
				if descending.Get() {
					return "工具名称 ↓"
				}
				return "工具名称 ↑"
			}).Style(mutedText)
		})
		ui.Text("版本").Style(versionCol, mutedText)
		ui.Text("来源").Style(scopeCol, mutedText)
		ui.Text("状态").Style(statusCol, mutedText)
		ui.Row().Style(actionCol).Children(func() {
			ui.Show(func() bool {
				return st.OutdatedCnt.Get() > 0 && st.SelectedTools.Len() == 0 && st.ToolQuery.Get() == "" && (st.ToolFilter.Get() == filterAll || st.ToolFilter.Get() == filterOutdated)
			}, func() {
				ui.ButtonBase().Label("全部升级").Style(s.Cursor(s.CursorPointer), s.Padding(5, 0)).Disabled(func() bool { return st.BusyMessage.Get() != "" }).OnClick(func() {
					st.RunMutation(c, "升级全部工具", func(ctx context.Context, wd string, onLine func(string)) (string, error) {
						return st.Client.Upgrade(ctx, wd, "", onLine)
					})
				}).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("全部升级 (%d)", st.OutdatedCnt.Get()) }).Style(mutedText, s.TextColor(accentFg))
				})
			}, func() { ui.Text("操作").Style(mutedText) })
		})
	})
}

func isGlobalSource(srcPath string) bool {
	if srcPath == "" {
		return true
	}
	globalDir := mise.GlobalConfigDir()
	if globalDir == "" {
		return false
	}
	cleanSrc := filepath.Clean(srcPath)
	cleanGlobal := filepath.Clean(globalDir)
	return cleanSrc == cleanGlobal || strings.HasPrefix(cleanSrc, cleanGlobal+string(filepath.Separator))
}

func truncateVersion(v string) string {
	return MiddleTruncatePath(v, 22)
}

func buildVersionMenu(st *State, c *ui.Context, v mise.ToolVersion, includeInstallNew bool) func(*ui.Menu) {
	spec := v.Tool + "@" + v.Version
	installPath := v.InstallPath
	toolName := v.Tool
	return func(m *ui.Menu) {
		busy := st.BusyMessage.Peek() != ""
		if !v.Installed {
			m.Item("安装 " + spec).Disabled(busy).OnClick(func() { st.installVersion(c, v) })
		} else {
			m.Item("设为当前项目版本").Disabled(busy).OnClick(func() { st.useVersion(c, v, false) })
			m.Item("设为全局默认版本").Disabled(busy).OnClick(func() { st.useVersion(c, v, true) })
		}
		if includeInstallNew {
			m.Item("安装其他版本…").Disabled(busy).OnClick(func() { st.openInstall(c, toolName) })
		}
		m.Separator()
		m.Item("复制工具名").OnClick(func() {
			c.WriteClipboard(toolName)
			c.Toast("已复制 " + toolName)
		})
		m.Item("复制版本规格 (" + spec + ")").OnClick(func() {
			c.WriteClipboard(spec)
			c.Toast("已复制 " + spec)
		})
		m.Item("复制安装路径").Disabled(installPath == "").OnClick(func() {
			c.WriteClipboard(installPath)
			c.Toast("已复制安装路径")
		})
		m.Item("在 Finder 中显示").Disabled(installPath == "").OnClick(func() {
			mygo.Shell.ShowItemInFolder(installPath)
		})
		if v.Installed {
			m.Separator()
			m.Item("卸载 " + spec).Danger().Disabled(st.BusyMessage.Peek() != "").OnClick(func() {
				st.PendingUninstall.Set(UninstallTarget{Tool: v.Tool, Version: v.Version})
				st.ConfirmUninstall.Set(true)
			})
		}
	}
}

func toolRow(st *State, g mise.ToolGroup, expanded *ui.Set[string]) {
	c := ui.Current()
	busy := func() bool { return st.BusyMessage.Get() != "" }
	selected := ui.NewSignal(false)
	ui.Watch(func() bool { return st.SelectedTools.Has(g.Name) }, func(v, _ bool) { selected.Set(v) })
	open := func() bool { return expanded.Has(g.Name) }
	primary := mise.ToolVersion{Tool: g.Name, Version: g.ActiveVersion}
	if len(g.Versions) > 0 {
		primary = g.Versions[0]
	}
	menu := buildVersionMenu(st, c, primary, true)
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(tableRow, s.Height(56), s.Hover(s.Background(cardSubtleBg)), s.When(open, s.Background(cardSubtleBg)), s.When(selected, s.Background(accentBg))).
			PopoverMenu(menu).Children(func() {
			ui.Checkbox(selected, "").Label("选择 " + g.Name).OnChange(func() { st.SelectedTools.Set(g.Name, selected.Peek()) })
			ui.ButtonBase().Label("版本详情 "+g.Name).Tooltip(g.Name+" · 查看版本和安装路径").Style(toolNameCol, s.Justify(s.Start), s.Height(s.Fill), s.Cursor(s.CursorPointer)).
				OnClick(func() { expanded.Toggle(g.Name) }).Children(func() {
				ui.Icon(func() *ui.SVG {
					if open() {
						return iconDown
					}
					return iconNext
				}).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				toolBadge(g.Name)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(toolDisplayName(g.Name)).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true))
					if backend, _ := stripBackendAndVersion(g.Name); backend != "" {
						ui.Text(backend).Style(sectionHeading)
					}
				})
			})
			ui.Row().Style(versionCol).Children(func() {
				ui.Text(truncateVersion(primary.Version)).Tooltip(primary.Version).Style(monoText, s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0))
				if n := len(g.Versions); n > 1 {
					ui.Button(fmt.Sprintf("+%d", n-1)).Tooltip(fmt.Sprintf("共 %d 个版本", n)).Style(s.Padding(2, 5), s.Radius(5), s.FontSize(11), s.TextColor(accentFg), s.NoShrink(true)).OnClick(func() { expanded.Toggle(g.Name) })
				}
			})
			ui.Row().Style(scopeCol).Children(func() {
				src := g.ActiveSource
				if primary.Source != nil {
					src = primary.Source.Path
				}
				switch {
				case src == "":
					ui.Text("—").Style(mutedText)
				case isGlobalSource(src):
					ui.Text("全局").Tooltip(ShortPath(src)).Style(mutedText)
				default:
					ui.Text("项目").Tooltip(ShortPath(src)).Style(pillAccent)
				}
			})
			ui.Row().Style(statusCol).Children(func() {
				switch {
				case g.HasMissing:
					ui.Text("缺少版本").Style(pillDanger)
				case g.Outdated != nil:
					ui.Text("↑ "+g.Outdated.Latest).Tooltip("可更新至 "+g.Outdated.Latest).Style(pillWarn, s.SingleLine(true), s.MaxWidth(86))
				case g.HasActive:
					ui.Text("已激活").Style(pillSuccess)
				default:
					ui.Text("未激活").Style(pillMuted)
				}
			})
			ui.Row().Style(actionCol).Children(func() {
				if g.HasMissing {
					if i := slices.IndexFunc(g.Versions, func(v mise.ToolVersion) bool { return !v.Installed }); i >= 0 {
						v := g.Versions[i]
						ui.Button("安装").Tooltip("安装 " + v.Version).Style(compactBtn).Disabled(busy).OnClick(func() { st.installVersion(c, v) })
					}
				} else if g.Outdated != nil {
					ui.Button("升级").Style(compactBtn, s.TextColor(accentFg)).Disabled(busy).Tooltip("升级到 " + g.Outdated.Latest).OnClick(func() {
						st.RunMutation(c, "升级 "+g.Name, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
							return st.Client.Upgrade(ctx, wd, g.Name, onLine)
						})
					})
				}
				ui.Button("⋯").Label("更多操作 "+g.Name).Tooltip("更多操作（也可右键打开）").Style(s.Padding(4, 8), s.Radius(6), s.FontSize(14)).PopoverMenuButton(menu)
			})
		})
		ui.Show(open, func() {
			details := ui.Column().Style(s.Width(s.Fill), s.Background(cardSubtleBg), s.Padding(10, 16, 12, 44), s.Gap(10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(hairlineCol))
			details.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
			details.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(fmt.Sprintf("%s  ·  %d 个版本", g.Name, len(g.Versions))).Style(mutedText, s.SingleLine(true), s.Grow(1), s.MinWidth(0))
					ui.Button("安装其他版本").Style(compactBtn).Disabled(busy).OnClick(func() { st.openInstall(c, g.Name) })
				})
				for _, v := range g.Versions {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).PopoverMenu(buildVersionMenu(st, c, v, false)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(v.Version).Style(monoText, s.SingleLine(true), s.FontWeight(s.Semibold)).Tooltip(v.Version)
								if !v.Installed {
									ui.Text("未安装").Style(pillDanger)
								} else if v.Active {
									ui.Text("已激活").Style(pillSuccess)
								}
								if v.Source != nil && v.Source.Path != "" {
									ui.Text(ShortPath(v.Source.Path)).Tooltip(v.Source.Path).Style(mutedText, s.SingleLine(true))
								}
							})
							if v.InstallPath != "" {
								ui.ButtonBase().Label("复制路径 "+v.Version).Style(s.Width(s.Fill), s.Justify(s.Start), s.Cursor(s.CursorPointer)).
									Tooltip(v.InstallPath + " · 点击复制").OnClick(func() { c.WriteClipboard(v.InstallPath); c.Toast("已复制安装路径") }).
									Children(func() {
										ui.Text(ShortPath(v.InstallPath)).Style(mutedText, s.SingleLine(true), s.MinWidth(0), s.Grow(1))
									})
							}
						})
						if v.Installed {
							ui.Button("设为项目版本").Style(compactBtn).Disabled(busy).OnClick(func() { st.useVersion(c, v, false) })
							ui.Button("设为全局版本").Style(compactBtn).Disabled(busy).OnClick(func() { st.useVersion(c, v, true) })
						} else {
							ui.Button("安装此版本").Style(compactBtn).Disabled(busy).OnClick(func() { st.installVersion(c, v) })
						}
						ui.Button("⋯").Label("版本操作 " + v.Version).Style(compactBtn).PopoverMenuButton(buildVersionMenu(st, c, v, false))
					})
				}
			})
		})
	})
}

func (st *State) installVersion(c *ui.Context, v mise.ToolVersion) {
	spec := v.Tool + "@" + v.Version
	st.RunMutation(c, "安装 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		return st.Client.Install(ctx, wd, spec, mise.ScopeInstallOnly, onLine)
	})
}

func (st *State) useVersion(c *ui.Context, v mise.ToolVersion, global bool) {
	spec := v.Tool + "@" + v.Version
	label := "项目使用 "
	if global {
		label = "全局使用 "
	}
	st.RunMutation(c, label+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
		return st.Client.Use(ctx, wd, spec, global, onLine)
	})
}

// Preserve a pasted version, but do not mistake the @ in npm:@scope/pkg for one.
func installSpec(tool, version string) string {
	tool, version = strings.TrimSpace(tool), strings.TrimSpace(version)
	_, name, _ := strings.Cut(tool, ":")
	if name == "" {
		name = tool
	}
	if version == "" || strings.LastIndexByte(name, '@') > 0 {
		return tool
	}
	return tool + "@" + version
}

func installDialog(st *State) {
	c := ui.Current()

	ui.Watch(st.InstallOpen.Get, func(open, wasOpen bool) {
		if !open && wasOpen {
			st.resetRemoteVersions()
		}
	})
	ui.Dialog(st.InstallOpen, func(panel ui.Element) {
		panel.Label("安装工具").Style(s.Width(536), s.Padding(20), s.Gap(12), s.Radius(12))

		highlightIdx := ui.NewSignal(-1)

		suggestions := ui.NewMemoFunc(func() []mise.RegistryTool {
			q := strings.ToLower(strings.TrimSpace(st.InstallTool.Get()))
			all := st.RegistryTools.Get()
			if q == "" || len(all) == 0 || q == strings.ToLower(st.RemoteForTool.Get()) {
				return nil
			}
			var exact, prefix, substr []mise.RegistryTool
			for _, item := range all {
				low := strings.ToLower(item.Short)
				if low == q {
					exact = append(exact, item)
				} else if strings.HasPrefix(low, q) {
					prefix = append(prefix, item)
				} else if strings.Contains(low, q) || strings.Contains(strings.ToLower(item.Backend), q) {
					substr = append(substr, item)
				}
			}
			out := append(exact, prefix...)
			out = append(out, substr...)
			if len(out) > 8 {
				out = out[:8]
			}
			return out
		}, nil)

		ui.Watch(st.InstallTool.Get, func(name, _ string) {
			if prev := st.RemoteForTool.Peek(); prev != "" && prev != strings.TrimSpace(name) {
				st.resetRemoteVersions()
				st.InstallVersion.Set("latest")
			}
			highlightIdx.Set(-1)
		})

		topRemote := ui.NewMemoFunc(func() []string {
			vers := st.RemoteVersions.Get()
			if len(vers) > 12 {
				return vers[:12]
			}
			return vers
		}, nil)

		var versionInput ui.Element

		doInstall := func() {
			tool := strings.TrimSpace(st.InstallTool.Peek())
			ver := strings.TrimSpace(st.InstallVersion.Peek())
			if err := mise.ValidateToolSpec(tool); err != nil {
				c.AddToast(ui.Toast{Title: "工具名称无效", Description: err.Error(), Type: "error"})
				return
			}
			if st.BusyMessage.Peek() != "" {
				return
			}
			spec := installSpec(tool, ver)
			if spec != tool {
				if err := mise.ValidateToolSpec(ver); err != nil {
					c.AddToast(ui.Toast{Title: "版本号无效", Description: err.Error(), Type: "error"})
					return
				}
			}
			var scope mise.UseScope
			switch st.InstallScope.Peek() {
			case 0:
				scope = mise.ScopeInstallOnly
			case 1:
				scope = mise.ScopeLocal
			case 2:
				scope = mise.ScopeGlobal
			}
			st.InstallOpen.Set(false)
			st.RunMutation(c, "安装 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
				return st.Client.Install(ctx, wd, spec, scope, onLine)
			})
		}

		// Keyboard navigation for registry suggestions (Up/Down to pick, Enter to accept)
		panel.OnKey(func(e ui.KeyEvent) bool {
			sugs := suggestions.Peek()
			if len(sugs) == 0 {
				return false
			}
			switch e.Key {
			case ui.KeyDown:
				idx := highlightIdx.Peek() + 1
				if idx >= len(sugs) {
					idx = 0
				}
				highlightIdx.Set(idx)
				return true
			case ui.KeyUp:
				idx := highlightIdx.Peek() - 1
				if idx < 0 {
					idx = len(sugs) - 1
				}
				highlightIdx.Set(idx)
				return true
			}
			return false
		})

		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("安装新工具或版本").Style(s.FontSize(17), s.FontWeight(s.Semibold))
			ui.Text("输入工具名或后端名称，用 ↑ ↓ 选择候选，回车查看版本。").Style(mutedText)
		})

		// Tool name field
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("工具名称").Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(st.InstallTool).
					Placeholder("例如: node, go, python, bun").
					OnSubmit(func() {
						sugs := suggestions.Peek()
						idx := highlightIdx.Peek()
						if idx >= 0 && idx < len(sugs) {
							picked := sugs[idx].Short
							st.InstallTool.Set(picked)
							highlightIdx.Set(-1)
							st.FetchRemoteVersions(c, picked)
							versionInput.Focus()
							return
						}
						if name := strings.TrimSpace(st.InstallTool.Peek()); name != "" {
							st.FetchRemoteVersions(c, name)
							versionInput.Focus()
						}
					}).
					Label("工具名称").
					Style(s.Grow(1)).
					Focus()

				ui.Button("查询版本").Disabled(func() bool {
					return strings.TrimSpace(st.InstallTool.Get()) == "" || st.RemoteLoading.Get()
				}).OnClick(func() {
					st.FetchRemoteVersions(c, st.InstallTool.Peek())
				})
			})

			// Registry suggestions
			ui.Show(func() bool { return len(suggestions.Get()) > 0 }, func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(68)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
						ui.Dynamic(func() {
							sugs := suggestions.Get()
							curIdx := highlightIdx.Get()
							for i, t := range sugs {
								tool := t
								isActive := i == curIdx
								btnStyle := compactBtn
								if isActive {
									btnStyle = s.Of(compactBtn, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
								}
								ui.Button(tool.Short).Style(btnStyle).OnClick(func() {
									st.InstallTool.Set(tool.Short)
									highlightIdx.Set(-1)
									st.FetchRemoteVersions(c, tool.Short)
									versionInput.Focus()
								})
							}
						})
					})
				})
			})

		})
		// Version field
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("版本号").Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.TextInput(st.InstallVersion).
				Placeholder("latest 或具体版本号，如 22, 1.24.0").
				OnSubmit(doInstall).
				Label("版本号").
				Style(s.Width(s.Fill)).
				Ref(&versionInput)

			ui.Show(st.RemoteLoading, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Label("加载可用版本")
					ui.Textf("正在查询 %s 可用版本…", st.RemoteForTool).Style(mutedText)
				})
			})

			ui.Show(func() bool { return len(topRemote.Get()) > 0 }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text("最近可用版本（点击选择）").Style(mutedText)
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(68)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
							ui.Button("latest").Style(compactBtn, s.When(func() bool { return st.InstallVersion.Get() == "latest" }, navRowSelected)).OnClick(func() {
								st.InstallVersion.Set("latest")
							})
							ui.For(topRemote, func(v string) string { return v }, func(v string) {
								ui.Button(v).Style(compactBtn, s.When(func() bool { return st.InstallVersion.Get() == v }, navRowSelected)).OnClick(func() {
									st.InstallVersion.Set(v)
								})
							})
						})
					})
				})
			})

		})
		// Scope selector
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("应用范围").Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.Segmented(st.InstallScope, "仅安装", "当前项目", "全局默认").
				FillEqually().
				Label("应用范围")
			ui.Text(func() string {
				switch st.InstallScope.Get() {
				case 1:
					return "写入当前项目配置  ·  " + ShortPath(st.WorkDir.Get())
				case 2:
					return "修改全局默认版本，影响未单独指定版本的项目。"
				default:
					return "仅下载到本机，保留现有版本配置。"
				}
			}).Style(mutedText, s.SingleLine(true))
		})

		// Footer buttons
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Text(func() string {
				tool := strings.TrimSpace(st.InstallTool.Get())
				if tool == "" {
					return ""
				}
				cmd := "mise install"
				switch st.InstallScope.Get() {
				case 1:
					cmd = "mise use"
				case 2:
					cmd = "mise use --global"
				}
				return cmd + " -- " + installSpec(tool, st.InstallVersion.Get())
			}).Style(monoText, s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextColor(accentFg))
			ui.Button("取消").OnClick(func() { st.InstallOpen.Set(false) })
			ui.PrimaryButton("开始安装").Disabled(func() bool {
				return strings.TrimSpace(st.InstallTool.Get()) == "" || st.BusyMessage.Get() != ""
			}).OnClick(doInstall)
		})
	})
}

func uninstallAlertDialog(st *State) {
	c := ui.Current()

	ui.AlertDialog(
		st.ConfirmUninstall,
		func() string {
			t := st.PendingUninstall.Get()
			return fmt.Sprintf("确认卸载 %s@%s？", t.Tool, t.Version)
		},
		"卸载将删除该版本的本地安装文件，如需再次使用可随时重新安装。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认卸载",
			Destructive: true,
			OnClick: func() {
				t := st.PendingUninstall.Peek()
				if t.Tool == "" || t.Version == "" {
					return
				}
				spec := t.Tool + "@" + t.Version
				st.RunMutation(c, "卸载 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
					return st.Client.Uninstall(ctx, wd, spec, onLine)
				})
			},
		},
	)
}
