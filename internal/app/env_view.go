package app

import (
	"fmt"
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"misegui/internal/mise"
)

func envDiffStatus(key, val string) string {
	sysVal, ok := os.LookupEnv(key)
	if !ok {
		return "added"
	}
	if sysVal != val {
		return "changed"
	}
	return "same"
}

func envView(st *State) {
	c := ui.Current()
	ui.OnCleanup(func() { st.ShowSecrets.Set(false) })

	filtered := ui.NewMemoFunc(func() []mise.EnvVar {
		all := st.EnvVars.Get()
		q := strings.ToLower(strings.TrimSpace(st.EnvQuery.Get()))
		mode := st.EnvFilter.Get()

		out := make([]mise.EnvVar, 0, len(all))
		for _, v := range all {
			if mode == 1 && v.Source == "" {
				continue
			}
			if mode == 2 && v.Tool == "" {
				continue
			}
			if mode == 3 && envDiffStatus(v.Key, v.Value) == "same" {
				continue
			}
			if q != "" {
				if !strings.Contains(strings.ToLower(v.Key), q) &&
					!strings.Contains(strings.ToLower(v.Value), q) &&
					!strings.Contains(strings.ToLower(v.Source), q) &&
					!strings.Contains(strings.ToLower(v.Tool), q) {
					continue
				}
			}
			out = append(out, v)
		}
		return out
	}, nil)

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Error banner if mise env failed
		ui.Show(func() bool { return st.EnvErr.Get() != "" }, func() {
			errorBanner(st, st.EnvErr)
		})

		ui.Row().Style(toolbar).Children(func() {
			ui.Segmented(st.EnvFilter, "全部", "配置", "工具", "与系统不同").Label("过滤来源")
			ui.Switch(st.ShowSecrets, "显示敏感值")
			ui.SearchField(st.EnvQuery).Placeholder("搜索变量、值或来源").Label("搜索环境变量").
				Style(s.Width(228), s.Height(32), s.Radius(8), s.Background(cardBg), s.MinWidth(132)).Ref(&st.EnvSearchRef)
		})

		scroll := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 24, 24, 24), s.Gap(12))
		ui.Watch(st.EnvQuery.Get, func(_, _ string) { scroll.ScrollTo(0, 0) })
		ui.Watch(st.EnvFilter.Get, func(_, _ int) { scroll.ScrollTo(0, 0) })
		scroll.Children(func() {
			// Grouped env cards: Added / Changed / Same
			ui.Dynamic(func() {
				list := filtered.Get()
				if len(list) == 0 {
					ui.Column().Style(cardStyle, s.Padding(44, 24), s.Align(s.Center), s.Gap(6)).Children(func() {
						if st.EnvQuery.Get() != "" || st.EnvFilter.Get() != 0 {
							ui.Text("没有匹配的环境变量").Style(cardTitle)
							ui.Button("清除筛选").OnClick(func() { st.EnvQuery.Set(""); st.EnvFilter.Set(0) })
						} else if st.Loading.Get() {
							ui.Spinner().Label("正在加载环境变量")
						} else if st.EnvErr.Get() == "" {
							ui.Text("当前目录没有由 mise 注入的环境变量").Style(mutedText)
						}
					})
					return
				}

				var added, changed, same []mise.EnvVar
				for _, v := range list {
					switch envDiffStatus(v.Key, v.Value) {
					case "added":
						added = append(added, v)
					case "changed":
						changed = append(changed, v)
					default:
						same = append(same, v)
					}
				}

				if len(added) > 0 {
					envGroupCard(st, c, "新增变量", pillSuccess, added)
				}
				if len(changed) > 0 {
					envGroupCard(st, c, "与系统环境不同", pillWarn, changed)
				}
				if len(same) > 0 {
					envGroupCard(st, c, "与系统环境相同", pillMuted, same)
				}
			})
		})
	})
}

func envGroupCard(st *State, c *ui.Context, heading string, badgeStyle s.Attr, vars []mise.EnvVar) {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(heading).Style(cardTitle)
			ui.Text(fmt.Sprintf("%d", len(vars))).Style(badgeStyle)
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for _, v := range vars {
				envRow(st, c, v)
			}
		})
	})
}

func envRow(st *State, c *ui.Context, v mise.EnvVar) {
	secret := IsSecretKey(v.Key)
	isPath := strings.EqualFold(v.Key, "PATH")

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Gap(6),
		s.Radius(10),
		s.Background(cardSubtleBg),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(v.Key).Style(monoText, s.FontWeight(s.Semibold))
				if v.Tool != "" {
					ui.Text("工具: " + v.Tool).Style(pillAccent)
				}
				if v.Source != "" {
					ui.Text(ShortPath(v.Source)).Style(pillMuted, s.SingleLine(true))
				}
				if secret {
					ui.Text("敏感").Style(pillWarn)
				}
			})

			val := v.Value
			key := v.Key
			ui.Button("复制值").Style(compactBtn).OnClick(func() {
				c.WriteClipboard(val)
				c.Toast("已复制 " + key)
			})
		})

		if isPath {
			var segs []string
			for _, seg := range strings.Split(v.Value, string(os.PathListSeparator)) {
				if seg = strings.TrimSpace(seg); seg != "" {
					segs = append(segs, seg)
				}
			}
			query := strings.ToLower(strings.TrimSpace(st.EnvQuery.Peek()))
			expanded := ui.NewSignal(query != "" && strings.Contains(strings.ToLower(v.Value), query))
			if len(segs) > 3 {
				ui.Button(func() string {
					if expanded.Get() {
						return "收起路径  ▴"
					}
					return fmt.Sprintf("显示全部 %d 条路径  ▾", len(segs))
				}).Style(compactBtn).OnClick(func() { expanded.Set(!expanded.Peek()) })
			}
			ui.Dynamic(func() {
				shown := segs
				if !expanded.Get() && len(segs) > 3 {
					shown = segs[:3]
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, seg := range shown {
						low := strings.ToLower(seg)
						isMiseSeg := strings.Contains(low, "/mise/") || strings.Contains(low, `\mise\`) || strings.HasSuffix(low, "shims")
						if isMiseSeg {
							ui.Row().Style(s.Width(s.Fill), s.Padding(3, 8), s.Radius(6), s.Background(accentBg), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text("mise").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(accentFg))
								ui.Text(ShortPath(seg)).Tooltip(seg).Style(monoText, s.TextColor(accentFg), s.SingleLine(true))
							})
						} else {
							ui.Text(ShortPath(seg)).Tooltip(seg).Style(monoText, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						}
					}
				})
			})
		} else {
			ui.Text(func() string {
				if secret && !st.ShowSecrets.Get() {
					return "••••••••••••••••"
				}
				return v.Value
			}).Style(monoText, s.TextColor(s.Palette.TextMuted))
		}
	})
}
