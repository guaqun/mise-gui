package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

func doctorView(st *State) {
	c := ui.Current()

	// Lazy-load doctor report on first visit
	if !st.DoctorLoaded.Peek() && !st.DoctorLoading.Peek() {
		st.RunDoctor(c)
	}

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Error banner if doctor command itself could not run
		ui.Show(func() bool { return st.DoctorErr.Get() != "" }, func() {
			errorBanner(st, st.DoctorErr)
		})

		// Main scrollable report
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
			// Action bar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("mise doctor 诊断报告").Style(cardTitle)
					ui.Show(st.DoctorLoading, func() {
						ui.Spinner().Label("正在诊断")
					})
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button("复制完整报告").Style(compactBtn).Disabled(func() bool {
						return st.DoctorReport.Get().RawOutput == ""
					}).OnClick(func() {
						raw := st.DoctorReport.Peek().RawOutput
						if raw != "" {
							c.WriteClipboard(raw)
							c.Toast("已复制完整诊断报告")
						}
					})

					ui.PrimaryButton("重新检查").Style(compactBtn).Disabled(func() bool {
						return st.DoctorLoading.Get()
					}).OnClick(func() {
						st.RunDoctor(c)
					})
				})
			})

			ui.Show(func() bool { return st.DoctorLoading.Get() && !st.DoctorLoaded.Get() }, func() {
				ui.Row().Style(cardStyle, s.Padding(40, 20), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label("正在运行 mise doctor")
					ui.Text("正在运行 mise doctor 健康检查…").Style(mutedText)
				})
			}, func() {
				ui.Dynamic(func() {
					rep := st.DoctorReport.Get()
					doctorContent(st, c, rep)
				})
			})
		})
	})
}

func doctorContent(st *State, c *ui.Context, rep mise.DoctorReport) {
	isHealthy := len(rep.Problems) == 0 && len(rep.Warnings) == 0

	// Hero status card: celebratory green check when healthy, bold KPI counters when issues exist
	ui.Column().Style(cardStyle).Children(func() {
		if isHealthy {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
				ui.Box().Style(
					s.Width(44),
					s.Height(44),
					s.Radius(999),
					s.Background(successFg),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Text("✓").Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
				})
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("环境健康").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(successFg))
					ui.Text("未发现 mise 配置或 PATH 问题，当前环境状态良好。").Style(mutedText)
				})
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(24)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("问题").Style(sectionHeading)
					ui.Text(fmt.Sprint(len(rep.Problems))).Style(kpiNumber, s.Dynamic(func() s.Attr {
						if len(rep.Problems) > 0 {
							return s.TextColor(dangerFg)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
				})
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("警告").Style(sectionHeading)
					ui.Text(fmt.Sprint(len(rep.Warnings))).Style(kpiNumber, s.Dynamic(func() s.Attr {
						if len(rep.Warnings) > 0 {
							return s.TextColor(warnFg)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
				})
			})
		}

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				if isHealthy {
					ui.Text("0 问题 · 0 警告").Style(pillSuccess)
				} else {
					if len(rep.Problems) > 0 {
						ui.Text(fmt.Sprintf("%d 个问题", len(rep.Problems))).Style(pillDanger)
					}
					if len(rep.Warnings) > 0 {
						ui.Text(fmt.Sprintf("%d 个警告", len(rep.Warnings))).Style(pillWarn)
					}
				}

				if rep.Activated != nil {
					if *rep.Activated {
						ui.Text("Shell 已激活").Style(pillSuccess)
					} else {
						ui.Text("GUI 进程未激活（Finder 启动属正常，终端激活状态以终端为准）").Style(pillMuted)
					}
				}

				if rep.ShimsOnPath != nil {
					if *rep.ShimsOnPath {
						ui.Text("Shims 在 PATH 中").Style(pillAccent)
					} else {
						ui.Text("Shims 未加入 PATH").Style(pillMuted)
					}
				}
			})

			if rep.Version != "" {
				ui.Text(rep.Version).Style(monoText, s.TextColor(s.Palette.TextMuted))
			}
		})
	})

	// Problems section (highlighted)
	if len(rep.Problems) > 0 {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(8),
			s.Radius(10),
			s.Background(dangerBg),
			s.BorderWidth(1),
			s.BorderColor(dangerFg),
		).Children(func() {
			ui.Text(fmt.Sprintf("发现 %d 个问题", len(rep.Problems))).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(dangerFg))
			for _, prob := range rep.Problems {
				p := prob
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Text("• "+p).Style(s.FontSize(12), s.TextColor(dangerFg), s.Grow(1))
					if mise.IsUntrustedError(p) {
						ui.PrimaryButton("信任配置").Style(compactBtn).OnClick(func() {
							st.TrustCurrentDir(c)
						})
					}
				})
			}
		})
	}

	// Warnings section (shadowed shims grouped & collapsed by directory, other warnings shown directly)
	if len(rep.Warnings) > 0 {
		shadowGroups, otherWarnings := mise.GroupDoctorWarnings(rep.Warnings)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(8),
			s.Radius(10),
			s.Background(warnBg),
			s.BorderWidth(1),
			s.BorderColor(warnFg),
		).Children(func() {
			ui.Text(fmt.Sprintf("%d 条警告", len(rep.Warnings))).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(warnFg))

			for _, g := range shadowGroups {
				group := g
				// Intentionally created per render so newly refreshed reports start collapsed.
				open := ui.NewSignal(false)
				label := fmt.Sprintf("%d 个命令被 %s 遮蔽", len(group.Items), group.Dir)
				ui.Collapsible(label, open, func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0, 4, 16), s.Gap(3)).Children(func() {
						for _, item := range group.Items {
							ui.Text("• "+item).Style(monoText, s.TextColor(warnFg))
						}
					})
				}).Style(s.Width(s.Fill), s.TextColor(warnFg))
			}

			for _, warn := range otherWarnings {
				ui.Text("• "+warn).Style(s.FontSize(12), s.TextColor(warnFg))
			}
		})
	}

	// Directories card
	if len(rep.Dirs) > 0 {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("mise 目录").Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, d := range rep.Dirs {
					dirPath := d.Path
					dirName := d.Name
					ui.Row().Style(subRowStyle).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(dirName).Style(pillMuted, s.MinWidth(68))
							ui.Text(ShortPath(dirPath)).Style(monoText, s.SingleLine(true))
						})
						ui.Button("复制").Style(compactBtn).OnClick(func() {
							c.WriteClipboard(dirPath)
							c.Toast("已复制 " + dirName + " 目录")
						})
					})
				}
			})
		})
	}

	// Raw output card
	if rep.RawOutput != "" {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("原始诊断输出").Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(12),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Text(rep.RawOutput).Style(monoText, s.TextColor(s.Palette.TextMuted))
			})
		})
	}
}
