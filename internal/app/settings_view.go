package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

const miseInstallDocsURL = "https://mise.jdx.dev/installing-mise.html"

func settingsView(st *State) {
	c := ui.Current()
	isBusy := func() bool { return st.BusyMessage.Get() != "" }

	// Lazy-load settings on first visit
	if !st.SettingsLoaded.Peek() && !st.SettingsLoading.Peek() {
		st.LoadSettings(c)
	}

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return st.SettingsErr.Get() != "" }, func() {
			errorBanner(st, st.SettingsErr)
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
			// Action bar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("mise 全局设置").Style(cardTitle)
					ui.Show(st.SettingsLoading, func() {
						ui.Spinner().Label("正在读取设置")
					})
				})

				ui.Button("重新检测").Style(compactBtn).Disabled(func() bool {
					return st.SettingsLoading.Get()
				}).OnClick(func() {
					st.LoadSettings(c)
				})
			})
			ui.Dynamic(func() {
				self := st.MiseSelf.Get()
				cur := st.GoSetGobin.Get()
				pathStatus := st.GoBinPath.Get()
				migrable := st.MigrableGoTools.Get()

				// Card 1: mise self-update & info (clearly distinguished from upgrading tools)
				miseSelfUpdateCard(st, c, self, isBusy)

				isIndependent := !cur.Effective

				// Main setting card: Go GOBIN strategy
				ui.Column().Style(cardStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text("Go 工具安装位置（GOBIN 策略）").Style(s.FontSize(15), s.FontWeight(s.Semibold))
							ui.Text("控制 mise 是否将 GOBIN 指向当前 Go 版本的安装目录（对应 mise 设置 go.set_gobin）。").Style(mutedText)
						})

						if !cur.Explicit {
							ui.Text("当前为 mise 默认（未显式设置）").Style(pillMuted)
						} else if isIndependent {
							ui.Text("当前: 独立目录 ~/go/bin").Style(pillSuccess)
						} else {
							ui.Text("当前: 显式 true（强制覆盖已有 GOBIN）").Style(pillAccent)
						}
					})

					// Two radio-style option cards (never a bare toggle)
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						gobinOptionCard(
							isIndependent,
							"独立目录 ~/go/bin",
							"推荐",
							pillSuccess,
							"go install 的工具装到 ~/go/bin，升级 Go 版本不受影响。需要 ~/go/bin 在 PATH 中（下方可检测并提示）。",
							"执行命令: mise settings set go.set_gobin false",
							isBusy,
							func() {
								if isIndependent {
									c.Toast("当前已启用独立目录 ~/go/bin")
									return
								}
								st.PendingGoBinIndependent.Set(true)
								st.ConfirmGoBinChange.Set(true)
							},
						)

						gobinOptionCard(
							!isIndependent,
							"随 Go 版本（mise 默认）",
							"mise 默认",
							pillMuted,
							"工具装到当前 Go 版本的 bin 目录（~/.local/share/mise/installs/go/<version>/bin），切换或升级 Go 后需在新版本下重新安装。",
							"执行命令: mise settings unset go.set_gobin",
							isBusy,
							func() {
								if !isIndependent && !cur.Explicit {
									c.Toast("当前已是 mise 默认策略")
									return
								}
								st.PendingGoBinIndependent.Set(false)
								st.ConfirmGoBinChange.Set(true)
							},
						)
					})

					// PATH detection hint box (honest, no false positives)
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(12, 14),
						s.Gap(6),
						s.Radius(8),
						s.Background(s.Palette.Background),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text("PATH 检测提示").Style(s.FontSize(12), s.FontWeight(s.Semibold))
								if pathStatus.InMiseEnv || len(pathStatus.FoundConfigs) > 0 {
									ui.Text("已检测到 go/bin 配置线索").Style(pillSuccess)
								} else {
									ui.Text("未在常见 Shell 配置中检测到 go/bin").Style(pillWarn)
								}
							})

							ui.Button("复制检测命令").Style(compactBtn).OnClick(func() {
								c.WriteClipboard(`echo $PATH | tr ':' '\n' | grep go/bin`)
								c.Toast("已复制终端 PATH 检测命令")
							})
						})

						if len(pathStatus.FoundConfigs) > 0 {
							var names []string
							for _, p := range pathStatus.FoundConfigs {
								names = append(names, ShortPath(p))
							}
							ui.Text("检测到相关配置: "+strings.Join(names, "、")).Style(mutedText)
						}
						ui.Text("由于 GUI 进程不继承交互式终端的完整 PATH，请以终端实际结果为准：确认终端里 echo $PATH 包含 ~/go/bin。").Style(mutedText)
					})

					// Collapsible guide for Go upgrades without reinstalling
					guideOpen := ui.NewSignal(false)
					ui.Collapsible("升级 Go 不重装的配套说明", guideOpen, func() {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(10, 14),
							s.Gap(6),
							s.Radius(8),
							s.Background(s.Palette.Background),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
						).Children(func() {
							ui.Text("• 选「独立目录 ~/go/bin」后，Go 升级只替换编译器本身，~/go/bin 里的已有工具原样可用，无需重装。").Style(mutedText)
							ui.Text("• 如果希望某个 Go 工具长期也由 mise 统一管理版本，可用 go: 后端单独安装，与本开关完全不冲突：").Style(mutedText)
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
								ui.Text("mise use -g go:golang.org/x/tools/gopls").Style(monoText)
								ui.Button("复制示例").Style(compactBtn).OnClick(func() {
									c.WriteClipboard("mise use -g go:golang.org/x/tools/gopls")
									c.Toast("已复制示例命令")
								})
							})
						})
					}).Style(s.Width(s.Fill))
				})

				// Existing Go tools migration card (split into Pending vs Existing/Skipped)
				pendingTools, existingTools := mise.PartitionMigratedGoTools(migrable)
				ui.Column().Style(cardStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text("已有 Go 工具迁移检测").Style(cardTitle)
							ui.Text("扫描 ~/.local/share/mise/installs/go/*/bin 下除 go / gofmt 外的可执行工具（仅复制，不删除原文件）。").Style(mutedText)
						})

						if len(pendingTools) > 0 {
							ui.PrimaryButton(fmt.Sprintf("一键迁移复制到 ~/go/bin (%d)", len(pendingTools))).
								Style(compactBtn).
								Disabled(isBusy).
								OnClick(func() {
									st.ConfirmGoMigrate.Set(true)
								})
						} else {
							ui.Button("无需迁移").Style(compactBtn).Disabled(true)
						}
					})

					if len(migrable) == 0 {
						ui.Text("未在 mise 管理的 Go 安装目录中发现需要迁移的第三方 Go 工具。").Style(mutedText)
					} else {
						// Section 1: Pending (not in ~/go/bin yet)
						if len(pendingTools) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text("待迁移").Style(sectionHeading)
									ui.Text(fmt.Sprintf("%d", len(pendingTools))).Style(pillAccent)
								})
								for _, t := range pendingTools {
									tool := t
									ui.Row().Style(subRowStyle).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
											ui.Text(tool.Name).Style(monoText, s.FontWeight(s.Semibold))
											ui.Text("Go " + tool.GoVersion).Style(pillMuted)
											ui.Text(formatFileMeta(tool.SourceSize, tool.SourceModTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
											ui.Text(ShortPath(tool.SourcePath)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
										})
										ui.Button("复制源路径").Style(compactBtn).OnClick(func() {
											c.WriteClipboard(tool.SourcePath)
											c.Toast("已复制 " + tool.Name + " 路径")
										})
									})
								}
							})
						}

						// Section 2: Existing in ~/go/bin (skipped by default)
						if len(existingTools) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text("已存在，已跳过").Style(sectionHeading)
									ui.Text(fmt.Sprintf("%d", len(existingTools))).Style(pillMuted)
								})
								ui.Text("installs 中的副本已闲置，升级 Go 时留在旧版本目录，无影响。").Style(mutedText)

								for _, t := range existingTools {
									tool := t
									ui.Column().Style(
										s.Width(s.Fill),
										s.Padding(10, 12),
										s.Gap(6),
										s.Radius(10),
										s.Background(cardSubtleBg),
									).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
											ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
												ui.Text(tool.Name).Style(monoText, s.FontWeight(s.Semibold))
												ui.Text("Go " + tool.GoVersion).Style(pillMuted)
												switch tool.Comparison {
												case mise.GoToolSame:
													ui.Text("已是同一份").Style(pillSuccess)
												case mise.GoToolTargetNewer:
													ui.Text("~/go/bin 的更新").Style(pillAccent)
												case mise.GoToolSourceNewer:
													ui.Text("installs 的更新").Style(pillWarn)
												default:
													ui.Text("大小不同").Style(pillWarn)
												}
											})

											ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
												if tool.Comparison != mise.GoToolSame {
													ui.Button("用 installs 的覆盖").Style(compactBtn).Disabled(isBusy).OnClick(func() {
														st.PendingOverwriteGoTool.Set(tool)
														st.ConfirmSingleGoOverwrite.Set(true)
													})
												}
												ui.Button("复制源路径").Style(compactBtn).OnClick(func() {
													c.WriteClipboard(tool.SourcePath)
													c.Toast("已复制 " + tool.Name + " 路径")
												})
											})
										})

										ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true)).Children(func() {
											ui.Text("~/go/bin: " + formatFileMeta(tool.TargetSize, tool.TargetModTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
											ui.Text("installs: " + formatFileMeta(tool.SourceSize, tool.SourceModTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
										})
									})
								}
							})
						}
					}
				})
			})
		})
	})
}

func miseSelfUpdateCard(st *State, c *ui.Context, self mise.MiseSelfInfo, isBusy func() bool) {
	_, _, upgradeCmd, canAutoUpgrade := mise.SelfUpdateCommand(self.Method)

	ui.Column().Style(cardStyle).Children(func() {
		// Card header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text("mise 本体与更新").Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text("管理 mise 命令行本体版本（区别于「工具与版本」页中升级 Node / Go 等开发工具的 mise upgrade）。").Style(mutedText)
			})

			switch self.Status {
			case mise.UpdateLatest:
				ui.Text("已是最新").Style(pillSuccess)
			case mise.UpdateAvailable:
				ui.Text("有新版 " + self.Latest).Style(pillWarn)
			case mise.UpdateUnavailable:
				ui.Text("无法检查").Style(pillMuted)
			default:
				ui.Text("未检查更新").Style(pillMuted)
			}
		})

		// Metadata rows: version, install method, binary path, latest version
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12, 14),
			s.Gap(8),
			s.Radius(8),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text("当前版本").Style(mutedText)
					verText := self.Current
					if verText == "" {
						verText = "检测中…"
					}
					ui.Text(verText).Style(monoText, s.FontWeight(s.Semibold))

					ui.Text("安装方式").Style(mutedText)
					methodStyle := pillMuted
					if self.Method == mise.InstallHomebrew || self.Method == mise.InstallScript {
						methodStyle = pillAccent
					}
					ui.Text(string(self.Method)).Style(methodStyle)

					if self.Latest != "" {
						ui.Text("最新版本").Style(mutedText)
						ui.Text(self.Latest).Style(monoText, s.FontWeight(s.Medium))
					}
				})
			})

			// Binary path & symlink target
			if self.BinaryPath != "" {
				binPath := self.BinaryPath
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("安装路径").Style(mutedText)
						pathLabel := ShortPath(binPath)
						if self.ResolvedPath != "" && self.ResolvedPath != binPath {
							pathLabel += " → " + ShortPath(self.ResolvedPath)
						}
						ui.Text(pathLabel).Style(monoText, s.SingleLine(true))
					})
					ui.Button("复制路径").Style(compactBtn).OnClick(func() {
						c.WriteClipboard(binPath)
						c.Toast("已复制 mise 路径")
					})
				})
			}
		})

		// Action buttons row
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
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

				if canAutoUpgrade {
					ui.PrimaryButton("升级 mise 本体").Style(compactBtn).Disabled(func() bool {
						return self.Status != mise.UpdateAvailable || isBusy()
					}).Tooltip("执行: " + upgradeCmd).OnClick(func() {
						st.ConfirmSelfUpdate.Set(true)
					})
				} else {
					ui.Button("打开更新文档").Style(compactBtn).OnClick(func() {
						mygo.Shell.OpenExternal(miseInstallDocsURL)
					})
					ui.Button("复制文档链接").Style(compactBtn).OnClick(func() {
						c.WriteClipboard(miseInstallDocsURL)
						c.Toast("已复制更新文档链接")
					})
				}
			})

			ui.Switch(st.CheckUpdateOnLaunch, "启动时检查更新")
		})

		// Built-in auto-update setting (self_update.auto)
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Radius(8),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(10),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			switch self.Method {
			case mise.InstallScript:
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("mise 内置自动更新（self_update.auto）").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text("通过 mise 自身的 self_update.auto 设置控制，GUI 不自建后台定时升级。").Style(mutedText)
				})
				enabled := st.SelfUpdateAuto.Get()
				btnLabel := "开启自动更新"
				if enabled {
					btnLabel = "关闭自动更新"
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
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("mise 内置自动更新（self_update.auto）").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text("Homebrew 安装由 brew 管理更新，不使用 mise 内置自动更新。").Style(mutedText)
				})
				ui.Switch(ui.NewSignal(false), "由 brew 管理").Disabled(true)
			default:
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("mise 内置自动更新（self_update.auto）").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text("当前安装方式未知，请通过原包管理器或官方安装文档管理更新。").Style(mutedText)
				})
				ui.Switch(ui.NewSignal(false), "不可用").Disabled(true)
			}
		})
	})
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

func gobinOptionCard(selected bool, title, badgeText string, badgeStyle s.Attr, desc, cmdHint string, disabled func() bool, onSelect func()) {
	// Clean selectable option card (highlighted border + tint when active, no bare radio dot)
	cardLook := s.Of(s.BorderWidth(1), s.BorderColor(cardBorderCol), s.Background(cardSubtleBg))
	if selected {
		cardLook = s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Background(cardBg))
	}

	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Radius(12),
			s.Gap(6),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			cardLook,
		).
		OnClick(func() {
			if disabled() {
				return
			}
			onSelect()
		}).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
					ui.Text(badgeText).Style(badgeStyle)
				})
				if selected {
					ui.Text("✓ 已启用").Style(pillAccent)
				}
			})
			ui.Text(desc).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Text(cmdHint).Style(monoText, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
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
