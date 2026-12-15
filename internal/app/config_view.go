package app

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"misegui/internal/mise"
)

func configView(st *State) {
	c := ui.Current()
	isSelected := ui.NewSelector(st.SelectedConfig)

	isModified := func() bool {
		_ = st.EditorState.Version()
		_ = st.ConfigDirtyTick.Get()
		return st.EditorBuf.Modified()
	}

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return st.ConfigListErr.Get() != "" }, func() {
			errorBanner(st, st.ConfigListErr)
		})

		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8, 24, 24, 24), s.Gap(16)).Children(func() {
			// Left card: loaded config files
			ui.Column().Style(
				cardStyle,
				s.Width(232), s.When(func() bool { return c.Size().Get().Width < 980 }, s.Width(202)),
				s.Height(s.Fill),
				s.Padding(0),
				s.Gap(0),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(12, 10),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(hairlineCol),
				).Children(func() {
					ui.Text("已加载配置").Style(cardTitle)
					ui.Button("+ 新建").Tooltip("创建项目 mise.toml").Style(compactBtn).OnClick(func() {
						st.CreateProjectConfig(c)
					})
				})

				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Padding(8), s.Gap(4)).Children(func() {
					ui.Show(func() bool { return len(st.Configs.Get()) == 0 }, func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(24, 12), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("📄").Style(s.FontSize(26))
							ui.Text("当前目录没有配置文件").Style(s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text("创建项目级 mise.toml 以锁定工具版本与环境变量。").Style(mutedText)
							ui.PrimaryButton("创建项目 mise.toml").Style(compactBtn).OnClick(func() {
								st.CreateProjectConfig(c)
							})
						})
					}, func() {
						ui.For(st.Configs, func(cfg mise.ConfigFile) string { return cfg.Path }, func(cfg mise.ConfigFile) {
							path := cfg.Path
							ui.Column().Style(
								listItemStyle,
								s.When(func() bool { return isSelected.Is(path) }, listItemSelected),
							).OnClick(func() {
								st.OpenConfig(c, path)
							}).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
									ui.Text(filepath.Base(cfg.Path)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
									if cfg.IsGlobal {
										ui.Text("全局").Style(pillAccent)
									} else {
										ui.Text("项目").Style(pillSuccess)
									}
								})
								ui.Text(ShortPath(cfg.Path)).Style(mutedText, s.SingleLine(true))
								if len(cfg.Tools) > 0 {
									ui.Text(fmt.Sprintf("%d 个工具", len(cfg.Tools))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								}
							})
						})
					})
				})
			})

			// Right card: TOML code editor
			ui.Column().Style(cardStyle, s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Padding(0), s.Gap(0)).Children(func() {
				ui.Show(func() bool { return st.SelectedConfig.Get() == "" }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
						ui.Text("选择左侧配置文件以查看或编辑").Style(cardTitle)
						ui.Text("支持 TOML 语法高亮、多光标编辑与 Cmd+S 快捷保存。").Style(mutedText)
					})
				}, func() {
					// Editor toolbar
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(12, 16),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(10),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(hairlineCol),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(func() string {
								return ShortPath(st.SelectedConfig.Get())
							}).Tooltip(st.SelectedConfig).Style(monoText, s.FontWeight(s.Medium), s.MinWidth(0), s.Grow(1), s.SingleLine(true))

							ui.Show(isModified, func() {
								ui.Text("未保存").Style(pillWarn)
							})
							ui.Show(st.ConfigSavedNotice, func() {
								ui.Text("✓ 已保存").Style(pillSuccess)
							})
						})

						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Button("复制路径").Style(compactBtn).OnClick(func() {
								p := st.SelectedConfig.Peek()
								if p != "" {
									c.WriteClipboard(p)
									c.Toast("已复制文件路径")
								}
							})

							ui.Button("重新加载").Style(compactBtn).OnClick(func() {
								st.guardUnsaved(func() { st.ReloadCurrentConfig(c) })
							})

							ui.PrimaryButton("保存 (⌘S)").Style(compactBtn).Disabled(func() bool {
								return !isModified()
							}).OnClick(func() {
								st.SaveCurrentConfig(c)
							})
						})
					})

					ui.Show(func() bool { return st.ConfigReadErr.Get() != "" }, func() {
						ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(dangerBg)).Children(func() {
							ui.Text(st.ConfigReadErr).Style(s.FontSize(12), s.TextColor(dangerFg))
						})
					})

					// Code editor
					editor.View(st.EditorState).Style(s.Width(s.Fill), s.Grow(1))

					// Editor footer
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(6, 16),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.BorderWidth(1, 0, 0, 0),
						s.BorderColor(s.Palette.Border),
						s.Background(s.Palette.Surface),
					).Children(func() {
						ui.Text(func() string {
							pos := st.EditorState.CursorPos()
							return fmt.Sprintf("行 %d, 列 %d · 共 %d 行", pos.Line+1, pos.Col+1, st.EditorBuf.LineCount())
						}).Style(mutedText)

						ui.Text("TOML").Tooltip("保存前自动校验语法并原子写入").Style(mutedText)
					})
				})
			})
		})
	})
}
