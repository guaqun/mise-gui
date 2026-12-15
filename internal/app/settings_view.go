package app

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

const miseInstallDocsURL = "https://mise.jdx.dev/installing-mise.html"

var settingsRowStyle = s.Of(
	s.Width(s.Fill),
	s.Padding(10, 0),
	s.Align(s.Center),
	s.Justify(s.SpaceBetween),
	s.Gap(12),
	s.BorderWidth(1, 0, 0, 0),
	s.BorderColor(hairlineCol),
)

func settingsView(st *State) {
	c := ui.Current()
	isBusy := func() bool { return st.BusyMessage.Get() != "" }

	if !st.SettingsLoaded.Peek() && !st.SettingsLoading.Peek() {
		st.LoadSettings(c)
	}

	ui.Watch(st.ProxyMode.Get, func(mode, _ int) {
		st.ApplyProxyMode(c, mode)
	})

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return st.SettingsErr.Get() != "" }, func() {
			errorBanner(st, st.SettingsErr)
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(6, 24, 20, 24), s.Gap(12)).Children(func() {
			ui.Dynamic(func() {
				self := st.MiseSelf.Get()
				cur := st.GoSetGobin.Get()
				pathStatus := st.GoBinPath.Get()
				migrable := st.MigrableGoTools.Get()

				// Card 1: mise 本体
				miseSelfUpdateCard(st, c, self, isBusy)

				// Card 2: 网络代理
				proxySettingsCard(st, c)

				// Card 3: Go 工具 (GOBIN + 迁移合并，零状态不渲染迁移行)
				goToolsSettingsCard(st, c, cur, pathStatus, migrable, isBusy)
			})
		})
	})
}

func miseSelfUpdateCard(st *State, c *ui.Context, self mise.MiseSelfInfo, isBusy func() bool) {
	_, _, upgradeCmd, canAutoUpgrade := mise.SelfUpdateCommand(self.Method)

	moreMenu := func(m *ui.Menu) {
		if self.BinaryPath != "" {
			binPath := self.BinaryPath
			m.Item("复制 mise 路径").Subtitle(ShortPath(binPath)).OnClick(func() {
				c.WriteClipboard(binPath)
				c.Toast("已复制 mise 路径")
			})
		}
		m.Item("打开官方更新文档").OnClick(func() {
			mygo.Shell.OpenExternal(miseInstallDocsURL)
		})
		m.Item("重新检测设置").OnClick(func() {
			st.LoadSettings(c)
		})
	}

	ui.Column().Style(cardStyle, s.Gap(0)).Children(func() {
		// Card header
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Text("mise 本体与更新").Style(cardTitle)
			ui.Button("⋯").Label("更多选项").Style(s.Padding(3, 8), s.Radius(8), s.FontSize(13)).PopoverMenuButton(moreMenu)
		})

		// Row 1: Version + Method + Status | Check Update + Upgrade (only when available)
		ui.Row().Style(settingsRowStyle).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				verText := self.Current
				if verText == "" {
					verText = "检测中…"
				}
				tip := ShortPath(self.BinaryPath)
				if self.ResolvedPath != "" && self.ResolvedPath != self.BinaryPath {
					tip += " → " + ShortPath(self.ResolvedPath)
				}
				ui.Text("版本").Style(mutedText)
				ui.Text(verText).Tooltip(tip).Style(monoText, s.FontWeight(s.Semibold))

				methodStyle := pillMuted
				if self.Method == mise.InstallHomebrew || self.Method == mise.InstallScript {
					methodStyle = pillAccent
				}
				ui.Text(string(self.Method)).Style(methodStyle)

				switch self.Status {
				case mise.UpdateLatest:
					ui.Text("已是最新").Style(pillSuccess)
				case mise.UpdateAvailable:
					ui.Text("有新版 " + self.Latest).Style(pillWarn)
				case mise.UpdateUnavailable:
					ui.Text("无法检查").Style(pillMuted)
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button(func() string {
					if st.SelfUpdateChecking.Get() {
						return "检查中…"
					}
					return "检查更新"
				}).Style(compactBtn).Disabled(func() bool {
					return st.SelfUpdateChecking.Get() || isBusy()
				}).OnClick(func() {
					st.CheckMiseUpdate(c)
				})

				if self.Status == mise.UpdateAvailable && canAutoUpgrade {
					ui.PrimaryButton("升级").Style(compactBtn).Disabled(isBusy).Tooltip("执行: " + upgradeCmd).OnClick(func() {
						st.ConfirmSelfUpdate.Set(true)
					})
				}
			})
		})

		// Row 2: Check update on launch
		ui.Row().Style(settingsRowStyle).Children(func() {
			ui.Text("启动时检查更新").Style(s.FontSize(13))
			ui.Switch(st.CheckUpdateOnLaunch, "")
		})

		// Row 3: Auto-update (Homebrew: single muted text; Script: toggle button)
		ui.Row().Style(settingsRowStyle, s.Padding(10, 0, 0, 0)).Children(func() {
			ui.Text("自动更新").Style(s.FontSize(13))
			switch self.Method {
			case mise.InstallScript:
				enabled := st.SelfUpdateAuto.Get()
				btnLabel := "开启"
				if enabled {
					btnLabel = "关闭"
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					if enabled {
						ui.Text("已开启").Style(pillSuccess)
					} else {
						ui.Text("已关闭").Style(pillMuted)
					}
					ui.Button(btnLabel).Style(compactBtn).Disabled(isBusy).OnClick(func() {
						st.PendingSelfUpdateAuto.Set(!enabled)
						st.ConfirmSelfUpdateAuto.Set(true)
					})
				})
			case mise.InstallHomebrew:
				ui.Text("由 Homebrew 管理更新").Style(mutedText)
			default:
				ui.Text("手动管理").Style(mutedText)
			}
		})
	})
}

func proxySettingsCard(st *State, c *ui.Context) {
	ui.Column().Style(cardStyle, s.Gap(0)).Children(func() {
		// Card header
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Text("网络代理").Style(cardTitle)
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button(func() string {
					if st.ProxyTesting.Get() {
						return "测试中…"
					}
					return "测试连接"
				}).Style(compactBtn).Disabled(st.ProxyTesting).OnClick(func() {
					st.TestProxyConnection(c)
				})
				ui.Button("重新读取").Style(compactBtn).OnClick(func() {
					st.RefreshProxyPreview(c)
				})
			})
		})

		// Row 1: Mode segmented
		ui.Row().Style(settingsRowStyle).Children(func() {
			ui.Text("代理模式").Style(s.FontSize(13))
			ui.Segmented(st.ProxyMode, "跟随系统", "手动", "不使用代理").Label("代理模式")
		})

		// Row 2: Live effective proxy
		ui.Row().Style(settingsRowStyle, s.Padding(10, 0, 0, 0)).Children(func() {
			ui.Text("当前生效").Style(s.FontSize(13))
			ui.Text(func() string {
				return st.ProxyResolved.Get().SourceDesc
			}).Style(monoText, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})

		if runtime.GOOS != "darwin" {
			ui.Text("Windows/Linux 暂不读取系统代理，「跟随系统」等价于继承环境变量。").Style(mutedText, s.Padding(6, 0, 0, 0))
		}

		ui.Show(func() bool { return st.ProxyResolved.Get().PACWarning != "" }, func() {
			ui.Text(func() string {
				return "⚠ " + st.ProxyResolved.Get().PACWarning
			}).Style(s.FontSize(12), s.TextColor(warnFg), s.Padding(6, 0, 0, 0))
		})

		ui.Show(func() bool { return st.ProxyTestResult.Get() != "" }, func() {
			ui.Text(st.ProxyTestResult).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(6, 0, 0, 0))
		})

		// Manual inputs only when Manual mode (1) is selected
		ui.Show(func() bool { return st.ProxyMode.Get() == 1 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(hairlineCol)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.TextInput(st.ProxyURL).
						Placeholder("http://127.0.0.1:7897（优先 HTTP 混合端口）").
						OnSubmit(func() { st.SaveManualProxy(c) }).
						Label("代理地址").
						Style(s.Grow(1))
					ui.PrimaryButton("保存").Style(compactBtn).OnClick(func() {
						st.SaveManualProxy(c)
					})
				})
				ui.TextInput(st.ProxyNoProxy).
					Placeholder("NO_PROXY: localhost,127.0.0.1,::1,.local").
					OnSubmit(func() { st.SaveManualProxy(c) }).
					Label("NO_PROXY").
					Style(s.Width(s.Fill))
				ui.Show(func() bool { return st.ProxyErr.Get() != "" }, func() {
					ui.Text(st.ProxyErr).Style(s.FontSize(12), s.TextColor(dangerFg))
				})
			})
		})
	})
}

func goToolsSettingsCard(st *State, c *ui.Context, cur mise.GoSetGobinSetting, pathStatus mise.GoBinPathStatus, migrable []mise.MigratedGoTool, isBusy func() bool) {
	isIndependent := !cur.Effective
	pendingTools, existingTools := mise.PartitionMigratedGoTools(migrable)

	ui.Column().Style(cardStyle, s.Gap(0)).Children(func() {
		// Card header
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Text("Go 工具安装位置（GOBIN 策略）").Style(cardTitle)
			if !cur.Explicit {
				ui.Text("当前为 mise 默认（未显式设置）").Style(pillMuted)
			} else if isIndependent {
				ui.Text("~/go/bin").Style(pillSuccess)
			} else {
				ui.Text("显式 true").Style(pillAccent)
			}
		})

		// Option 1: Independent ~/go/bin
		gobinCompactOptionRow(
			isIndependent,
			"独立目录 ~/go/bin",
			"推荐",
			pillSuccess,
			"go install 装到 ~/go/bin，升级 Go 版本不受影响。",
			isBusy,
			func() {
				if isIndependent {
					return
				}
				st.PendingGoBinIndependent.Set(true)
				st.ConfirmGoBinChange.Set(true)
			},
		)

		// Option 2: Follow Go version (mise default)
		gobinCompactOptionRow(
			!isIndependent,
			"随 Go 版本目录",
			"mise 默认",
			pillMuted,
			"装到当前 Go 版本的 bin 目录，升级 Go 后需重装。",
			isBusy,
			func() {
				if !isIndependent && !cur.Explicit {
					return
				}
				st.PendingGoBinIndependent.Set(false)
				st.ConfirmGoBinChange.Set(true)
			},
		)

		// PATH warning row ONLY when ~/go/bin is NOT detected in mise env or shell rc
		if !pathStatus.InMiseEnv && len(pathStatus.FoundConfigs) == 0 {
			ui.Row().Style(settingsRowStyle).Children(func() {
				ui.Text("⚠ 未在常见 Shell 配置中检测到 ~/go/bin，请确认终端 PATH 包含它。").Style(s.FontSize(12), s.TextColor(warnFg), s.Grow(1))
				ui.Button("复制检测命令").Style(compactBtn).OnClick(func() {
					c.WriteClipboard(`echo $PATH | tr ':' '\n' | grep go/bin`)
					c.Toast("已复制检测命令")
				})
			})
		}

		// Migration row ONLY rendered when migrable tools exist (zero state renders nothing!)
		if len(migrable) > 0 {
			migrateOpen := ui.NewSignal(false)
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(hairlineCol)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					summary := fmt.Sprintf("检测到 %d 个 installs 中的 Go 工具（%d 待迁移 / %d 已跳过）", len(migrable), len(pendingTools), len(existingTools))
					ui.Text(summary).Style(s.FontSize(12), s.FontWeight(s.Medium))
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						if len(pendingTools) > 0 {
							ui.PrimaryButton(fmt.Sprintf("一键迁移 (%d)", len(pendingTools))).Style(compactBtn).Disabled(isBusy).OnClick(func() {
								st.ConfirmGoMigrate.Set(true)
							})
						}
						ui.Button(func() string {
							if migrateOpen.Get() {
								return "收起 ▴"
							}
							return "详情 ▾"
						}).Style(compactBtn).OnClick(func() {
							migrateOpen.Set(!migrateOpen.Peek())
						})
					})
				})

				ui.Show(migrateOpen, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0, 0, 0)).Children(func() {
						for _, t := range pendingTools {
							tool := t
							ui.Row().Style(subRowStyle).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(tool.Name).Style(monoText, s.FontWeight(s.Semibold))
									ui.Text("待迁移").Style(pillAccent)
									ui.Text("Go " + tool.GoVersion).Style(pillMuted)
									ui.Text(formatFileMeta(tool.SourceSize, tool.SourceModTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
								ui.Button("复制路径").Style(compactBtn).OnClick(func() {
									c.WriteClipboard(tool.SourcePath)
									c.Toast("已复制路径")
								})
							})
						}
						for _, t := range existingTools {
							tool := t
							ui.Row().Style(subRowStyle).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(tool.Name).Style(monoText, s.FontWeight(s.Semibold))
									ui.Text("已跳过").Style(pillMuted)
									switch tool.Comparison {
									case mise.GoToolSame:
										ui.Text("已是同一份").Style(pillSuccess)
									case mise.GoToolTargetNewer:
										ui.Text("~/go/bin 更新").Style(pillAccent)
									case mise.GoToolSourceNewer:
										ui.Text("installs 更新").Style(pillWarn)
									default:
										ui.Text("大小不同").Style(pillWarn)
									}
									ui.Text(fmt.Sprintf("目标 %s / 源 %s", formatFileMeta(tool.TargetSize, tool.TargetModTime), formatFileMeta(tool.SourceSize, tool.SourceModTime))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
								})
								if tool.Comparison != mise.GoToolSame {
									ui.Button("覆盖").Style(compactBtn).Disabled(isBusy).OnClick(func() {
										st.PendingOverwriteGoTool.Set(tool)
										st.ConfirmSingleGoOverwrite.Set(true)
									})
								}
							})
						}
					})
				})
			})
		}

		// Compact collapsible details for Go upgrade notes
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 0, 0, 0)).Children(func() {
			guideOpen := ui.NewSignal(false)
			ui.Collapsible("说明与 go: 后端示例", guideOpen, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 0, 0, 14), s.Gap(4)).Children(func() {
					ui.Text("• 独立目录下，升级 Go 只换编译器，~/go/bin 工具原样可用。").Style(mutedText)
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text("• 需 mise 管版本可用: mise use -g go:golang.org/x/tools/gopls").Style(mutedText)
						ui.Button("复制").Style(s.Padding(2, 6), s.FontSize(11)).OnClick(func() {
							c.WriteClipboard("mise use -g go:golang.org/x/tools/gopls")
							c.Toast("已复制")
						})
					})
				})
			}).Style(s.Width(s.Fill))
		})
	})
}

func gobinCompactOptionRow(selected bool, title, badgeText string, badgeStyle s.Attr, desc string, disabled func() bool, onSelect func()) {
	ui.Row().
		Style(
			settingsRowStyle,
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).
		OnClick(func() {
			if disabled() {
				return
			}
			onSelect()
		}).
		Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(badgeText).Style(badgeStyle)
				})
				ui.Text(desc).Style(mutedText)
			})
			if selected {
				ui.Text("✓ 已启用").Style(pillAccent)
			}
		})
}

func formatFileMeta(size int64, modTime interface{ Format(string) string }) string {
	var sizeStr string
	switch {
	case size >= 1024*1024:
		sizeStr = fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		sizeStr = fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		sizeStr = fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf("%s · %s", sizeStr, modTime.Format("2006-01-02 15:04"))
}

func selfUpdateConfirmDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmSelfUpdate,
		"确认升级 mise 本体？",
		func() string {
			info := st.MiseSelf.Get()
			_, _, cmd, _ := mise.SelfUpdateCommand(info.Method)
			return fmt.Sprintf("将执行 %s，升级 mise 命令行本体（%s → %s）。此操作仅升级 mise 本体，不会影响已安装的开发工具和配置文件。", cmd, info.Current, info.Latest)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认升级",
			OnClick: func() {
				st.RunMiseSelfUpdate(c)
			},
		},
	)
}

func selfUpdateAutoConfirmDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmSelfUpdateAuto,
		func() string {
			if st.PendingSelfUpdateAuto.Get() {
				return "确认开启 mise 自动更新？"
			}
			return "确认关闭 mise 自动更新？"
		},
		func() string {
			val := "false"
			if st.PendingSelfUpdateAuto.Get() {
				val = "true"
			}
			return fmt.Sprintf("将执行 mise settings set self_update.auto %s，修改全局 ~/.config/mise/config.toml 的 [settings]。", val)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认修改",
			OnClick: func() {
				st.ApplySelfUpdateAuto(c, st.PendingSelfUpdateAuto.Peek())
			},
		},
	)
}

func gobinConfirmDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmGoBinChange,
		func() string {
			if st.PendingGoBinIndependent.Get() {
				return "确认切换为「独立目录 ~/go/bin」？"
			}
			return "确认恢复为「随 Go 版本（mise 默认）」？"
		},
		func() string {
			cmd := "mise settings unset go.set_gobin"
			if st.PendingGoBinIndependent.Get() {
				cmd = "mise settings set go.set_gobin false"
			}
			return fmt.Sprintf("将执行 %s，修改全局配置 ~/.config/mise/config.toml 的 [settings]。此更改会影响所有终端和项目，不仅限于本 GUI。", cmd)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认修改",
			OnClick: func() {
				st.ApplyGoBinSetting(c, st.PendingGoBinIndependent.Peek())
			},
		},
	)
}

func goMigrateConfirmDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmGoMigrate,
		"确认迁移待迁移的 Go 工具到 ~/go/bin？",
		func() string {
			pending, existing := mise.PartitionMigratedGoTools(st.MigrableGoTools.Get())
			msg := fmt.Sprintf("将复制 %d 个待迁移工具到 %s。", len(pending), ShortPath(mise.DefaultGoBinDir()))
			if len(existing) > 0 {
				msg += fmt.Sprintf("另有 %d 个工具在 ~/go/bin 已存在，将自动跳过不覆盖。", len(existing))
			}
			msg += "原 installs 目录中的文件不会被移动或删除。"
			return msg
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "确认复制",
			OnClick: func() {
				st.MigratePendingGoTools(c)
			},
		},
	)
}

func goSingleOverwriteConfirmDialog(st *State) {
	c := ui.Current()
	ui.AlertDialog(
		st.ConfirmSingleGoOverwrite,
		func() string {
			t := st.PendingOverwriteGoTool.Get()
			return fmt.Sprintf("确认用 installs 中的 %s 覆盖 ~/go/bin？", t.Name)
		},
		func() string {
			t := st.PendingOverwriteGoTool.Get()
			return fmt.Sprintf(
				"~/go/bin 当前：%s\ninstalls (Go %s)：%s\n\n覆盖后 ~/go/bin 中的旧文件将不保留（installs 中的源文件不会被删除）。",
				formatFileMeta(t.TargetSize, t.TargetModTime),
				t.GoVersion,
				formatFileMeta(t.SourceSize, t.SourceModTime),
			)
		},
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label:       "确认覆盖",
			Destructive: true,
			OnClick: func() {
				st.OverwriteSingleGoTool(c, st.PendingOverwriteGoTool.Peek())
			},
		},
	)
}
