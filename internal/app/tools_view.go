package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

func toolsView(st *State) {
	c := ui.Current()
	isBusy := func() bool { return st.BusyMessage.Get() != "" }

	filtered := ui.NewMemoFunc(func() []mise.ToolGroup {
		all := st.Tools.Get()
		q := strings.ToLower(strings.TrimSpace(st.ToolQuery.Get()))
		mode := st.ToolFilter.Get()

		out := make([]mise.ToolGroup, 0, len(all))
		for _, g := range all {
			if mode == 1 && !g.HasActive {
				continue
			}
			if mode == 2 && g.Outdated == nil {
				continue
			}
			if q != "" {
				matched := strings.Contains(strings.ToLower(g.Name), q)
				if !matched {
					for _, v := range g.Versions {
						if strings.Contains(strings.ToLower(v.Version), q) {
							matched = true
							break
						}
					}
				}
				if !matched {
					continue
				}
			}
			out = append(out, g)
		}
		return out
	}, nil)

	openInstall := func() {
		st.InstallTool.Set("")
		st.InstallVersion.Set("latest")
		st.RemoteVersions.Set(nil)
		st.RemoteForTool.Set("")
		st.InstallOpen.Set(true)
		st.LoadRegistry(c)
	}

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Error banner if mise ls failed (with 1-click Trust for untrusted configs)
		ui.Show(func() bool { return st.ErrorMsg.Get() != "" }, func() {
			errorBanner(st, st.ErrorMsg)
		})

		// Scrollable dashboard: KPI overview cards + filter bar + single white tool list card
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
			// Top KPI overview cards row
			ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				// KPI 1: Active tools
				ui.Column().Style(kpiCardStyle).Children(func() {
					ui.Text("已激活工具").Style(sectionHeading)
					ui.Text(func() string {
						return fmt.Sprint(st.ActiveCnt.Get())
					}).Style(kpiNumber, s.TextColor(successFg))
					ui.Text(func() string {
						return fmt.Sprintf("共 %d 个已安装", len(st.Tools.Get()))
					}).Style(mutedText)
				})

				// KPI 2: Outdated tools
				ui.Column().Style(kpiCardStyle).Children(func() {
					ui.Text("可更新").Style(sectionHeading)
					ui.Text(func() string {
						return fmt.Sprint(st.OutdatedCnt.Get())
					}).Style(kpiNumber, s.Dynamic(func() s.Attr {
						if st.OutdatedCnt.Get() > 0 {
							return s.TextColor(warnFg)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
					ui.Text(func() string {
						if st.OutdatedCnt.Get() > 0 {
							return "可一键升级"
						}
						return "全部已是最新"
					}).Style(mutedText)
				})

				// KPI 3: Current workspace
				ui.Column().Style(kpiCardStyle).Children(func() {
					ui.Text("当前目录").Style(sectionHeading)
					ui.Text(func() string {
						wd := st.WorkDir.Get()
						base := filepath.Base(wd)
						if base == "" || base == "/" {
							return ShortPath(wd)
						}
						return base
					}).Style(s.FontSize(20), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(func() string {
						return ShortPath(st.WorkDir.Get())
					}).Style(mutedText, s.SingleLine(true))
				})

				// KPI 4: mise version (click to jump to Settings)
				ui.Column().Style(kpiCardStyle, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(func() {
					st.Page.Set(PageSettings)
				}).Children(func() {
					ui.Text("mise 本体").Style(sectionHeading)
					ui.Text(func() string {
						tok := mise.ExtractVersionToken(st.MiseVersion.Get())
						if tok == "" {
							return "…"
						}
						return tok
					}).Style(s.FontSize(20), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text("前往设置检查更新 →").Style(mutedText)
				})
			})

			// Filter & action toolbar row
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.SearchField(st.ToolQuery).
						Placeholder("搜索工具名或版本号… (⌘F)").
						Label("搜索工具").
						Style(s.Width(240)).
						Ref(&st.ToolsSearchRef)

					ui.Segmented(st.ToolFilter, "全部", "已激活", "可更新").Label("过滤工具")
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Show(func() bool { return st.OutdatedCnt.Get() > 0 }, func() {
						ui.Button(func() string {
							return fmt.Sprintf("全部升级 (%d)", st.OutdatedCnt.Get())
						}).Style(compactBtn).Disabled(isBusy).OnClick(func() {
							st.RunMutation(c, "升级全部工具", func(ctx context.Context, wd string, onLine func(string)) (string, error) {
								return st.Client.Upgrade(ctx, wd, "", onLine)
							})
						})
					})

					ui.PrimaryButton("+ 安装工具").Style(compactBtn).Disabled(isBusy).OnClick(openInstall)
				})
			})

			// Batch action bar when tools are selected
			ui.Show(func() bool { return st.SelectedTools.Len() > 0 }, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(10, 16),
					s.Radius(12),
					s.Background(accentBg),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(10),
				).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("已选择 %d 个工具", st.SelectedTools.Len())
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(accentFg))

					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.PrimaryButton("批量升级").Style(compactBtn).Disabled(isBusy).OnClick(func() {
							st.BatchUpgradeSelected(c)
						})
						ui.Button("批量卸载").Style(dangerBtn).Disabled(isBusy).OnClick(func() {
							st.ConfirmBatchUninstall.Set(true)
						})
						ui.Button("取消选择").Style(compactBtn).OnClick(func() {
							st.SelectedTools.Clear()
						})
					})
				})
			})

			// Tool list inside one floating white card
			ui.Show(func() bool { return st.Loading.Get() && len(st.Tools.Get()) == 0 }, func() {
				ui.Row().Style(cardStyle, s.Padding(40, 20), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label("正在加载工具")
					ui.Text("正在加载 mise 工具列表…").Style(mutedText)
				})
			}, func() {
				ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
					ui.Column().Style(
						cardStyle,
						s.Padding(44, 24),
						s.Align(s.Center),
						s.Gap(12),
					).Children(func() {
						ui.Text("📦").Style(s.FontSize(34))
						ui.Text(func() string {
							if strings.TrimSpace(st.ToolQuery.Get()) != "" || st.ToolFilter.Get() != 0 {
								return "没有匹配的工具"
							}
							return "当前目录还没有安装任何工具"
						}).Style(s.FontSize(16), s.FontWeight(s.Semibold))
						ui.Text("可以从 mise registry 安装运行时，或在当前项目创建 mise.toml 管理版本。").Style(mutedText)
						ui.Row().Style(s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
							ui.PrimaryButton("+ 安装第一个工具").Disabled(isBusy).OnClick(openInstall)
							ui.Button("创建 mise.toml").OnClick(func() {
								st.Page.Set(PageConfig)
								st.CreateProjectConfig(c)
							})
						})
					})
				}, func() {
					ui.Column().Style(cardStyle, s.Padding(8, 0), s.Gap(0)).Children(func() {
						ui.For(filtered, func(g mise.ToolGroup) string { return g.Name }, func(g mise.ToolGroup) {
							toolCard(st, g)
						})
					})
				})
			})
		})
	})
}

func toolBadge(name string) {
	low := strings.ToLower(name)
	var tag string
	var bg, fg s.Color
	switch {
	case low == "go" || low == "golang":
		tag, bg, fg = "Go", s.LightDark(s.Hex("#e0f2fe"), s.Hex("#0c4a6e")), s.LightDark(s.Hex("#0369a1"), s.Hex("#7dd3fc"))
	case low == "node" || low == "nodejs":
		tag, bg, fg = "JS", successBg, successFg
	case low == "python":
		tag, bg, fg = "Py", warnBg, warnFg
	case low == "java":
		tag, bg, fg = "Jv", dangerBg, dangerFg
	case low == "rust" || low == "cargo":
		tag, bg, fg = "Rs", warnBg, warnFg
	case low == "bun" || low == "deno" || low == "pnpm" || low == "yarn":
		tag, bg, fg = strings.ToUpper(low[:2]), accentBg, accentFg
	case low == "zig":
		tag, bg, fg = "Zg", warnBg, warnFg
	case low == "uv" || low == "ruby" || low == "php":
		tag, bg, fg = strings.ToUpper(low[:2]), accentBg, accentFg
	default:
		if len(name) >= 2 {
			tag = strings.ToUpper(name[:2])
		} else {
			tag = strings.ToUpper(name)
		}
		bg, fg = s.Palette.SurfaceHover, s.Palette.Text
	}
	ui.Box().Style(
		s.Width(28),
		s.Height(28),
		s.Radius(7),
		s.Background(bg),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(tag).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
	})
}

func toolCard(st *State, g mise.ToolGroup) {
	c := ui.Current()
	isBusy := func() bool { return st.BusyMessage.Get() != "" }
	toolName := g.Name

	selectedSig := ui.NewSignal(ui.Untrack(func() bool { return st.SelectedTools.Has(toolName) }))
	ui.Watch(func() bool { return st.SelectedTools.Has(toolName) }, func(has, _ bool) {
		if selectedSig.Peek() != has {
			selectedSig.Set(has)
		}
	})
	ui.Watch(selectedSig.Get, func(checked, _ bool) {
		if checked {
			st.SelectedTools.Add(toolName)
		} else {
			st.SelectedTools.Delete(toolName)
		}
	})

	// Tool row inside the main white card; outdated tools get a 4px amber left accent bar
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(14, 20),
		s.Gap(10),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(hairlineCol),
	)
	if g.Outdated != nil {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(0, 0, 1, 4),
			s.BorderColor(s.Palette.Warning),
		)
	}

	ui.Column().Style(rowStyle).Children(func() {
		// Card header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Checkbox(selectedSig, "").Label("选择 " + toolName)
				toolBadge(toolName)
				ui.Text(toolName).Style(s.FontSize(15), s.FontWeight(s.Semibold))

				if g.HasActive {
					ui.Text("当前 " + g.ActiveVersion).Style(pillSuccess, s.FontWeight(s.Bold))
				} else {
					ui.Text("未激活").Style(pillMuted)
				}

				if g.Outdated != nil {
					ui.Text("可更新 → " + g.Outdated.Latest).Style(pillWarn)
				}

				if g.HasMissing {
					ui.Text("缺少安装").Style(pillDanger)
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				if g.Outdated != nil {
					latest := g.Outdated.Latest
					ui.PrimaryButton("升级到 " + latest).Style(compactBtn).Disabled(isBusy).OnClick(func() {
						st.RunMutation(c, "升级 "+toolName, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
							return st.Client.Upgrade(ctx, wd, toolName, onLine)
						})
					})
				}

				ui.Button("+ 安装版本").Style(compactBtn).Disabled(isBusy).OnClick(func() {
					st.InstallTool.Set(toolName)
					st.InstallVersion.Set("latest")
					st.InstallOpen.Set(true)
					st.FetchRemoteVersions(c, toolName)
				})
			})
		})

		if g.ActiveSource != "" {
			ui.Text("来源: "+ShortPath(g.ActiveSource)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}

		// Versions list
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for _, v := range g.Versions {
				versionRow(st, v)
			}
		})
	})
}

func versionRow(st *State, v mise.ToolVersion) {
	c := ui.Current()
	isBusy := func() bool { return st.BusyMessage.Get() != "" }
	spec := v.Tool + "@" + v.Version
	installPath := v.InstallPath

	moreMenu := func(m *ui.Menu) {
		m.Item("复制工具名").OnClick(func() {
			c.WriteClipboard(v.Tool)
			c.Toast("已复制 " + v.Tool)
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

	verWeight := s.Medium
	if v.Active {
		verWeight = s.Bold
	}

	ui.Row().Style(subRowStyle).PopoverMenu(moreMenu).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(v.Version).Style(monoText, s.FontWeight(verWeight))

			if v.Active {
				ui.Text("激活").Style(pillAccent)
			}
			if !v.Installed {
				ui.Text("未安装").Style(pillDanger)
			}
			if v.RequestedVersion != "" && v.RequestedVersion != v.Version {
				ui.Text("请求: " + v.RequestedVersion).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
			if v.Source != nil && v.Source.Path != "" {
				ui.Text(ShortPath(v.Source.Path)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if !v.Installed {
				ui.PrimaryButton("安装").Style(compactBtn).Disabled(isBusy).OnClick(func() {
					st.RunMutation(c, "安装 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
						return st.Client.Install(ctx, wd, spec, mise.ScopeInstallOnly, onLine)
					})
				})
			} else {
				ui.Button("设为项目").Style(compactBtn).Disabled(isBusy).OnClick(func() {
					st.RunMutation(c, "项目使用 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
						return st.Client.Use(ctx, wd, spec, false, onLine)
					})
				})
				ui.Button("设为全局").Style(compactBtn).Disabled(isBusy).OnClick(func() {
					st.RunMutation(c, "全局使用 "+spec, func(ctx context.Context, wd string, onLine func(string)) (string, error) {
						return st.Client.Use(ctx, wd, spec, true, onLine)
					})
				})
			}
			ui.Button("⋯").Label("更多操作").Tooltip("更多操作（右键行也可打开）").Style(s.Padding(4, 8), s.FontSize(13)).PopoverMenuButton(moreMenu)
		})
	})
}

func installDialog(st *State) {
	c := ui.Current()

	ui.Dialog(st.InstallOpen, func(panel ui.Element) {
		panel.Label("安装工具").Style(s.Width(520), s.Padding(20), s.Gap(14), s.Radius(12))

		highlightIdx := ui.NewSignal(-1)

		suggestions := ui.NewMemoFunc(func() []mise.RegistryTool {
			q := strings.ToLower(strings.TrimSpace(st.InstallTool.Get()))
			all := st.RegistryTools.Get()
			if q == "" || len(all) == 0 {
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

		ui.Watch(st.InstallTool.Get, func(_, _ string) {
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
			spec := tool
			if ver != "" && !strings.Contains(tool, "@") {
				if err := mise.ValidateToolSpec(ver); err != nil {
					c.AddToast(ui.Toast{Title: "版本号无效", Description: err.Error(), Type: "error"})
					return
				}
				spec = tool + "@" + ver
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
			ui.Text("支持 ↑↓ 选择候选、回车确认、Esc 关闭；支持 registry 短名称或 aqua:... 后端。").Style(mutedText)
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
						doInstall()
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
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
						ui.Button("latest").Style(compactBtn).OnClick(func() {
							st.InstallVersion.Set("latest")
						})
						ui.For(topRemote, func(v string) string { return v }, func(v string) {
							ui.Button(v).Style(compactBtn).OnClick(func() {
								st.InstallVersion.Set(v)
							})
						})
					})
				})
			})
		})

		// Scope selector
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("应用范围").Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.Segmented(st.InstallScope, "仅安装 (install)", "当前项目 (use)", "全局生效 (use -g)").
				FillEqually().
				Label("应用范围")
		})

		// Footer buttons
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").OnClick(func() { st.InstallOpen.Set(false) })
			ui.PrimaryButton("开始安装").Disabled(func() bool {
				return strings.TrimSpace(st.InstallTool.Get()) == ""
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
