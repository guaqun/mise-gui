package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/uv"
)

func pythonView(st *State) {
	c := ui.Current()
	ps := st.Python

	if !ps.Loaded.Peek() && !ps.Loading.Peek() {
		ps.LoadProject(c, st)
	}

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Top sub-bar: sub-tab switcher (当前工作区 / 扫描总览) + uv version & binary path
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(4, 24, 10, 24),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
		).Children(func() {
			ui.Segmented(ps.SubTab, "当前工作区", "项目扫描总览").Label("Python 视图切换")

			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(ps.UVAvailable, func() {
					ui.Text(func() string {
						v := ps.UVVersion.Get()
						if v == "" {
							return "uv"
						}
						return v
					}).Tooltip(ps.UVBinary).Style(pillAccent)
					ui.Text(func() string {
						return ShortPath(ps.UVBinary.Get())
					}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}, func() {
					ui.Text("未安装 uv").Style(pillWarn)
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(ps.SubTab.Get, func(tab int) {
				if tab == 1 {
					pythonScanView(st)
				} else {
					ui.Show(ps.Loaded, func() { pythonDetailView(st) }, func() {
						ui.Row().Style(toolbar, s.Justify(s.Center)).Children(func() {
							ui.Spinner().Label("读取 Python 环境")
							ui.Text("正在读取当前项目…").Style(mutedText)
						})
					})
				}
			})
		})
	})
}

func pythonDetailView(st *State) {
	c := ui.Current()
	ps := st.Python
	isBusy := func() bool { return st.BusyMessage.Get() != "" }

	filteredPkgs := ui.NewMemoFunc(func() []uv.Package {
		all := ps.Packages.Get()
		q := strings.ToLower(strings.TrimSpace(ps.PkgQuery.Get()))
		if q == "" {
			return all
		}
		var out []uv.Package
		for _, p := range all {
			if strings.Contains(strings.ToLower(p.Name), q) ||
				strings.Contains(strings.ToLower(p.Version), q) ||
				strings.Contains(strings.ToLower(p.EditableLocation), q) {
				out = append(out, p)
			}
		}
		return out
	}, nil)

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
		// Missing Python in mise hint banner
		ui.Show(func() bool { return ps.MissingPyHint.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(12, 16),
				s.Radius(12),
				s.Background(warnBg),
				s.BorderWidth(1),
				s.BorderColor(warnFg),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
			).Children(func() {
				ui.Text(ps.MissingPyHint).Style(s.FontSize(12), s.TextColor(warnFg), s.Grow(1))
				ui.PrimaryButton("前往工具页安装 Python").Style(compactBtn).OnClick(func() {
					st.Page.Set(PageTools)
					st.openInstall(c, "python")
				})
			})
		})

		// If uv is not installed, show clean empty state with mise install button (never curl!)
		ui.Show(func() bool { return !ps.UVAvailable.Get() }, func() {
			ui.Column().Style(cardStyle, s.Padding(40, 24), s.Align(s.Center), s.Gap(12)).Children(func() {
				toolBadge("python")
				ui.Text("未检测到 uv").Style(s.FontSize(17), s.FontWeight(s.Semibold))
				ui.Text("uv 用于管理 Python 项目的 .venv 与依赖锁定（Python 版本本身仍由 mise 统一管理）。").Style(mutedText)
				ui.PrimaryButton("用 mise 安装 uv (mise use -g uv@latest)").Disabled(isBusy).OnClick(func() {
					ps.InstallUVViaMise(c, st)
				})
			})
		}, func() {
			ui.Dynamic(func() {
				proj := ps.Project.Get()
				lockOutdated := ps.LockOutdated.Get()
				uvAuto := ps.UVVenvAuto.Get()

				// Non-Python project empty state
				if proj.Type == uv.TypeNone {
					ui.Column().Style(cardStyle, s.Padding(44, 24), s.Align(s.Center), s.Gap(10)).Children(func() {
						toolBadge("python")
						ui.Text("当前目录不是 Python 项目").Style(s.FontSize(16), s.FontWeight(s.Semibold))
						ui.Text("未检测到 pyproject.toml、requirements.txt 或 .venv。你可以切换项目目录，或使用「项目扫描总览」发现所有 Python 项目。").Style(mutedText)
						ui.Row().Style(s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
							ui.PrimaryButton("进入项目扫描总览").Style(compactBtn).OnClick(func() {
								ps.SubTab.Set(1)
								if !ps.Scanned.Peek() && !ps.Scanning.Peek() {
									ps.StartScan(c)
								}
							})
							ui.Button("切换项目目录…").Style(compactBtn).OnClick(func() {
								st.ChooseWorkDir(c)
							})
						})
					})
					return
				}

				// 1) Project Overview & Actions Card
				ui.Column().Style(cardStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(proj.Name).Style(s.FontSize(17), s.FontWeight(s.Bold))
							projectTypeBadge(proj.Type)
							if proj.PythonVersionFile != "" {
								ui.Text(".python-version: " + proj.PythonVersionFile).Style(pillMuted)
							}
							if proj.RequiresPython != "" {
								ui.Text("requires-python: " + proj.RequiresPython).Style(pillMuted)
							}
							if lockOutdated {
								ui.Text("锁文件已过期").Style(pillWarn)
							}
						})

						ui.Show(ps.Loading, func() { ui.Spinner().Label("正在刷新环境") })
					})

					// Action buttons strictly scoped to project type
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
						switch proj.Type {
						case uv.TypeUV:
							ui.PrimaryButton("同步依赖 (uv sync)").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.SyncProject(c, st, false)
							})
							ui.Button("按锁文件同步 (--locked)").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.SyncProject(c, st, true)
							})
						case uv.TypePyproject:
							ui.PrimaryButton("生成锁文件并同步").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.ConfirmGenLockSync.Set(true)
							})
						case uv.TypeRequirements:
							ui.PrimaryButton("创建环境并安装").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.ConfirmReqInstall.Set(true)
							})
						}

						if proj.Venv.Status == uv.VenvMissing && (proj.Type == uv.TypeUV || proj.Type == uv.TypePyproject) {
							ui.Button("创建 .venv").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.CreateVenv(c, st)
							})
						}

						if proj.Venv.Status != uv.VenvMissing {
							ui.Button("环境操作 ▾").Style(compactBtn).PopoverMenuButton(func(m *ui.Menu) {
								m.Item("在 Finder 打开").OnClick(func() { mygo.Shell.ShowItemInFolder(proj.Venv.Path) })
								m.Item("复制解释器路径").Disabled(proj.Venv.PythonPath == "").OnClick(func() {
									c.WriteClipboard(proj.Venv.PythonPath)
									c.Toast("已复制解释器路径")
								})
								m.Separator()
								m.Item("重建环境…").Disabled(st.BusyMessage.Peek() != "").OnClick(func() { ps.ConfirmRebuildVenv.Set(true) })
								m.Item("删除 .venv…").Danger().Disabled(st.BusyMessage.Peek() != "").OnClick(func() {
									if ps.VenvSizeBytes.Peek() < 0 && !ps.VenvSizeLoading.Peek() {
										ps.ComputeVenvSize(c)
									}
									ps.ConfirmDeleteVenv.Set(true)
								})
							})
							ui.Button("复制激活命令 ▾").Style(compactBtn).PopoverMenuButton(func(m *ui.Menu) {
								if runtime.GOOS == "windows" {
									cmd := `.\.venv\Scripts\Activate.ps1`
									m.Item("PowerShell").Subtitle(cmd).OnClick(func() {
										c.WriteClipboard(cmd)
										c.Toast("已复制: " + cmd)
									})
									return
								}
								fishCmd := "source .venv/bin/activate.fish"
								bashCmd := "source .venv/bin/activate"
								m.Item("fish").Subtitle(fishCmd).OnClick(func() {
									c.WriteClipboard(fishCmd)
									c.Toast("已复制: " + fishCmd)
								})
								m.Item("bash / zsh").Subtitle(bashCmd).OnClick(func() {
									c.WriteClipboard(bashCmd)
									c.Toast("已复制: " + bashCmd)
								})
							})
						}
					})

					// mise linkage banner
					if proj.Type == uv.TypeUV && !uvAuto.Enabled {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 14),
							s.Radius(10),
							s.Background(accentBg),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(10),
						).Children(func() {
							ui.Text("mise 联动：开启 python.uv_venv_auto 后，终端 cd 进目录自动激活 .venv（写入项目 mise.toml）。").Style(s.FontSize(12), s.TextColor(accentFg), s.Grow(1))
							ui.PrimaryButton("一键开启 (--local)").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.ConfirmEnableAuto.Set(true)
							})
						})
					} else if proj.Type == uv.TypeUV && uvAuto.Enabled {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("mise 自动激活 .venv 已开启").Style(pillSuccess)
							ui.Text("python.uv_venv_auto = "+uvAuto.Effective).Style(monoText, s.TextColor(s.Palette.TextMuted))
						})
					} else if proj.Type == uv.TypeRequirements {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 14),
							s.Radius(10),
							s.Background(cardSubtleBg),
							s.Align(s.Center),
							s.Gap(8),
						).Children(func() {
							ui.Text("提示：requirements 项目如需 mise 自动激活 .venv，可在项目 mise.toml 中手动配置 [env] _.python.venv = { path = \".venv\", create = true }。").Style(mutedText)
						})
					}
				})

				// 2) .venv Health & Metadata Card
				ui.Column().Style(cardStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(".venv 虚拟环境状态").Style(cardTitle)
							venvStatusBadge(proj.Venv)
						})

						if proj.Venv.Status != uv.VenvMissing {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Show(func() bool { return ps.VenvSizeBytes.Get() >= 0 }, func() {
									ui.Text(func() string {
										return "约 " + formatBytes(ps.VenvSizeBytes.Get())
									}).Style(pillMuted)
								})
								ui.Button(func() string {
									if ps.VenvSizeLoading.Get() {
										return "计算中…"
									}
									return "计算大小"
								}).Style(compactBtn).Disabled(func() bool {
									return ps.VenvSizeLoading.Get()
								}).OnClick(func() {
									ps.ComputeVenvSize(c)
								})
							})
						}
					})

					switch proj.Venv.Status {
					case uv.VenvMissing:
						ui.Text("当前项目尚未创建 .venv 虚拟环境。").Style(mutedText)
					case uv.VenvBroken:
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(12, 14),
							s.Radius(10),
							s.Background(dangerBg),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(10),
						).Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text("虚拟环境已失效").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(dangerFg))
								ui.Text(proj.Venv.BrokenReason).Style(s.FontSize(12), s.TextColor(dangerFg))
							})
							ui.PrimaryButton("重建环境").Style(compactBtn).Disabled(isBusy).OnClick(func() {
								ps.ConfirmRebuildVenv.Set(true)
							})
						})
					case uv.VenvHealthy:
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(16)).Children(func() {
								if proj.Venv.PythonVersion != "" {
									ui.Text("Python "+proj.Venv.PythonVersion).Style(monoText, s.FontWeight(s.Semibold))
								}
								ui.Text(func() string {
									if ps.PackagesLoaded.Get() {
										return fmt.Sprintf("已安装包: %d", len(ps.Packages.Get()))
									}
									return fmt.Sprintf("已安装包: %d (dist-info)", proj.Venv.DistInfoCount)
								}).Style(mutedText)
								if !proj.Venv.LastModified.IsZero() {
									ui.Text("最近修改: " + proj.Venv.LastModified.Format("2006-01-02 15:04")).Style(mutedText)
								}
							})
							ui.Text("解释器: "+ShortPath(proj.Venv.PythonPath)).Style(monoText, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							if proj.Venv.Home != "" {
								ui.Text("基础 Python: "+ShortPath(proj.Venv.Home)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							}
						})
					}

					// Dependency conflicts from `uv pip check`
					ui.Show(func() bool { return len(ps.DepIssues.Get()) > 0 }, func() {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(10, 14),
							s.Radius(10),
							s.Background(warnBg),
							s.Gap(4),
						).Children(func() {
							ui.Text("依赖冲突检查 (uv pip check)").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(warnFg))
							ui.Dynamic(func() {
								for _, issue := range ps.DepIssues.Get() {
									ui.Text("• "+issue).Style(monoText, s.TextColor(warnFg))
								}
							})
						})
					})
				})

				// 3) Installed Packages Card (only when .venv is healthy)
				if proj.Venv.Status == uv.VenvHealthy {
					ui.Column().Style(cardStyle).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text("包列表").Style(cardTitle)
								ui.Badge(func() string {
									return fmt.Sprintf("%d", len(filteredPkgs.Get()))
								})
							})
							ui.SearchField(ps.PkgQuery).
								Placeholder("搜索包名或版本… (⌘F)").
								Label("搜索 Python 包").
								Style(s.Width(220)).
								Ref(&ps.PkgSearchRef)
						})

						ui.Show(func() bool { return ps.PackagesErr.Get() != "" }, func() {
							ui.Text(ps.PackagesErr).Style(s.FontSize(12), s.TextColor(dangerFg))
						})

						ui.Dynamic(func() {
							pkgs := filteredPkgs.Get()
							if !ps.PackagesLoaded.Get() && ps.PackagesErr.Get() == "" {
								ui.Text("正在读取已安装包…").Style(mutedText)
								return
							}
							if len(pkgs) == 0 {
								if ps.PkgQuery.Get() != "" {
									ui.Button("没有匹配的包，清除搜索").Style(compactBtn).OnClick(func() { ps.PkgQuery.Set("") })
								} else {
									ui.Text("当前环境没有已安装的包").Style(mutedText)
								}
								return
							}
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								for _, pkg := range pkgs {
									p := pkg
									ui.Row().Style(subRowStyle).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
											ui.Text(p.Name).Style(monoText, s.FontWeight(s.Semibold))
											if p.EditableLocation != "" {
												ui.Text("本地").Style(pillAccent)
												ui.Text(ShortPath(p.EditableLocation)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
											}
										})
										ui.Text(p.Version).Style(monoText, s.TextColor(s.Palette.TextMuted))
									})
								}
							})
						})
					})
				}
			})
		})
	})
}

func pythonScanView(st *State) {
	c := ui.Current()
	ps := st.Python

	filtered := ui.NewMemoFunc(func() []uv.ProjectInfo {
		all := ps.ScanProjects.Get()
		q := strings.ToLower(strings.TrimSpace(ps.ScanQuery.Get()))
		mode := ps.ScanFilter.Get()

		var out []uv.ProjectInfo
		for _, p := range all {
			if mode == 1 && p.Venv.Status != uv.VenvMissing {
				continue
			}
			if mode == 2 && p.Venv.Status != uv.VenvBroken {
				continue
			}
			if mode == 3 && p.Venv.Status != uv.VenvHealthy {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(p.Name), q) && !strings.Contains(strings.ToLower(p.Dir), q) {
				continue
			}
			out = append(out, p)
		}
		return out
	}, nil)

	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
		// Scan roots card
		ui.Column().Style(cardStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("扫描根目录").Style(cardTitle)
					ui.Text("扫描深度上限 4 层，跳过 .git / node_modules / .venv 内部与符号链接目录，最多 500 个项目。").Style(mutedText)
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button("+ 添加根目录").Style(compactBtn).OnClick(func() {
						ps.AddScanRoot(c, st)
					})
					ui.Show(ps.Scanning, func() {
						ui.Button("取消扫描").Style(dangerBtn).OnClick(func() {
							ps.CancelScan()
						})
					}, func() {
						ui.PrimaryButton("开始扫描").Style(compactBtn).Disabled(func() bool {
							return len(ps.ScanRoots.Get()) == 0
						}).OnClick(func() {
							ps.StartScan(c)
						})
					})
				})
			})

			ui.Dynamic(func() {
				roots := ps.ScanRoots.Get()
				if len(roots) == 0 {
					ui.Text("尚未配置扫描根目录，请点击「+ 添加根目录」。").Style(mutedText)
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					for _, r := range roots {
						dir := r
						ui.Row().Style(s.Padding(4, 10), s.Radius(999), s.Background(cardSubtleBg), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(ShortPath(dir)).Style(monoText)
							ui.Button("×").Label("移除 "+dir).Style(s.Padding(0, 4), s.FontSize(12)).OnClick(func() {
								ps.RemoveScanRoot(st, dir)
							})
						})
					}
				})
			})
		})

		// Filter & Search bar
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.SearchField(ps.ScanQuery).
					Placeholder("搜索项目名或路径… (⌘F)").
					Label("搜索 Python 项目").
					Style(s.Width(220)).
					Ref(&ps.ScanSearchRef)
				ui.Segmented(ps.ScanFilter, "全部", "无环境", "已失效", "健康").Label("过滤项目状态")
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(ps.Scanning, func() {
					ui.Spinner().Label("正在扫描")
				})
				ui.Badge(func() string {
					return fmt.Sprintf("%d 个项目", len(filtered.Get()))
				})
			})
		})

		ui.Show(ps.ScanTruncated, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Radius(10), s.Background(warnBg)).Children(func() {
				ui.Text("扫描结果已达上限（500 个项目），已截断显示。可缩小扫描根目录范围。").Style(s.FontSize(12), s.TextColor(warnFg))
			})
		})

		// Results card
		ui.Column().Style(cardStyle, s.Padding(8, 0), s.Gap(0)).Children(func() {
			ui.Dynamic(func() {
				list := filtered.Get()
				if len(list) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(36, 20), s.Align(s.Center), s.Gap(6)).Children(func() {
						if !ps.Scanned.Get() && !ps.Scanning.Get() {
							ui.Text("点击上方「开始扫描」发现所有 Python 项目").Style(cardTitle)
							ui.Text("一眼查看哪些项目缺少 .venv 或解释器已失效，点击任意行即可切换到详情。").Style(mutedText)
						} else if ps.Scanning.Get() {
							ui.Text("正在扫描中…").Style(mutedText)
						} else {
							ui.Text("没有匹配的 Python 项目").Style(mutedText)
							if ps.ScanFilter.Get() != 0 || ps.ScanQuery.Get() != "" {
								ui.Button("清除筛选").Style(compactBtn).OnClick(func() { ps.ScanFilter.Set(0); ps.ScanQuery.Set("") })
							}
						}
					})
					return
				}

				for _, p := range list {
					proj := p
					ui.Row().
						Style(
							s.Width(s.Fill),
							s.Padding(12, 18),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(12),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.BorderWidth(0, 0, 1, 0),
							s.BorderColor(hairlineCol),
						).
						OnClick(func() {
							st.SetWorkDir(c, proj.Dir)
							ps.SubTab.Set(0)
						}).
						Children(func() {
							ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Text(proj.Name).Style(s.FontSize(14), s.FontWeight(s.Semibold))
									projectTypeBadge(proj.Type)
									venvStatusBadge(proj.Venv)
								})
								ui.Text(ShortPath(proj.Dir)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})

							lm := proj.EffectiveLastModified()
							if !lm.IsZero() {
								ui.Text("最近修改 "+lm.Format("2006-01-02")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							}
						})
				}
			})
		})
	})
}

func projectTypeBadge(t uv.ProjectType) {
	switch t {
	case uv.TypeUV:
		ui.Text("uv").Style(pillAccent)
	case uv.TypePyproject:
		ui.Text("pyproject").Style(pillPurple)
	case uv.TypeRequirements:
		ui.Text("requirements").Style(pillCyan)
	case uv.TypeVenvOnly:
		ui.Text("仅 .venv").Style(pillMuted)
	default:
		ui.Text("非 Python").Style(pillMuted)
	}
}

func venvStatusBadge(v uv.VenvInfo) {
	switch v.Status {
	case uv.VenvHealthy:
		label := "健康"
		if v.PythonVersion != "" {
			label = "健康 · Python " + v.PythonVersion
		}
		ui.Text(label).Style(pillSuccess)
	case uv.VenvBroken:
		ui.Text("已失效").Style(pillDanger)
	default:
		ui.Text("无 .venv").Style(pillWarn)
	}
}

func formatBytes(sz int64) string {
	switch {
	case sz >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GB", float64(sz)/(1024*1024*1024))
	case sz >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(sz)/(1024*1024))
	case sz >= 1024:
		return fmt.Sprintf("%.1f KB", float64(sz)/1024)
	default:
		return fmt.Sprintf("%d B", sz)
	}
}

func pythonConfirmDialogs(st *State) {
	c := ui.Current()
	ps := st.Python

	ui.AlertDialog(
		ps.ConfirmDeleteVenv,
		"确认删除虚拟环境 (.venv)？",
		func() string {
			v := ps.Project.Get().Venv
			msg := fmt.Sprintf("将删除 %s。", ShortPath(v.Path))
			if sz := ps.VenvSizeBytes.Get(); sz >= 0 {
				msg += fmt.Sprintf("（大小约 %s）", formatBytes(sz))
			} else if ps.VenvSizeLoading.Get() {
				msg += "（正在计算占用大小…）"
			}
			if v.IsSymlink {
				msg += "\n检测到 .venv 是符号链接，仅删除链接本身，不会删除目标目录内容。"
			} else {
				msg += "\n仅删除 .venv 目录，项目源码与配置文件不受影响。"
			}
			return msg
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认删除",
			Destructive: true,
			OnClick: func() {
				ps.DeleteVenv(c, st)
			},
		},
	)

	ui.AlertDialog(
		ps.ConfirmRebuildVenv,
		"确认重建虚拟环境 (.venv)？",
		func() string {
			proj := ps.Project.Get()
			return fmt.Sprintf("将删除 %s 并按项目类型（%s）重新创建/同步依赖。", ShortPath(filepath.Join(proj.Dir, ".venv")), proj.Type)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认重建",
			Destructive: true,
			OnClick: func() {
				ps.RebuildVenv(c, st)
			},
		},
	)

	ui.AlertDialog(
		ps.ConfirmGenLockSync,
		"生成 uv.lock 并同步依赖？",
		"当前 pyproject 项目尚无 uv.lock。执行 uv sync 将在项目目录下新增 uv.lock 锁文件并创建/同步 .venv。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认生成并同步",
			OnClick: func() {
				ps.SyncProject(c, st, false)
			},
		},
	)

	ui.AlertDialog(
		ps.ConfirmReqInstall,
		"创建 .venv 并安装 requirements.txt？",
		func() string {
			msg := "requirements.txt 项目无锁文件，依赖版本可能无法完全复现。将创建 .venv 并通过 uv pip install -r requirements.txt 安装到该项目环境中。"
			if ps.Project.Get().Venv.Status == uv.VenvBroken {
				msg = "检测到当前 .venv 已失效，将先删除失效环境再重新创建。\n\n" + msg
			}
			return msg
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认安装",
			OnClick: func() {
				ps.InstallRequirements(c, st)
			},
		},
	)

	ui.AlertDialog(
		ps.ConfirmEnableAuto,
		"开启项目自动激活 .venv？",
		"将执行 mise settings set --local python.uv_venv_auto \"create|source\"，仅写入当前项目的 mise.toml（不影响全局）。写入后需确保项目配置已通过 mise trust 信任才会生效。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认开启",
			OnClick: func() {
				ps.EnableUVVenvAutoLocal(c, st)
			},
		},
	)
}
