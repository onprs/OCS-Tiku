package uiapp

import (
	"context"
	"fmt"
	"math"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

func (a *App) renderDashboardPage() {
	c := ui.Current()
	stopped := &atomic.Bool{}
	ui.OnCleanup(func() { stopped.Store(true) })

	dashboard := ui.NewSignalFunc(DashboardData{}, nil)
	loading := ui.NewSignal(true)
	loadErr := ui.NewSignal("")
	ocsConfig := ui.NewSignal("")
	configErr := ui.NewSignal("")
	configExpanded := ui.NewSignal(false)

	fetchDashboard := func() {
		go func() {
			data, err := a.client.GetDashboard(context.Background())
			if stopped.Load() {
				return
			}
			c.Post(func() {
				if stopped.Load() {
					return
				}
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				dashboard.Set(data)
			})
		}()
	}

	fetchConfig := func() {
		go func() {
			raw, err := a.client.GetOCSConfig(context.Background())
			if stopped.Load() {
				return
			}
			c.Post(func() {
				if stopped.Load() {
					return
				}
				if err != nil {
					configErr.Set(err.Error())
					return
				}
				configErr.Set("")
				ocsConfig.Set(raw)
			})
		}()
	}

	fetchDashboard()
	fetchConfig()
	if !a.disablePolling {
		stopPoll := scheduleRepeating(c, a.refreshInterval, stopped, fetchDashboard)
		ui.OnCleanup(stopPoll)
	}

	// 测试答题产生新记录后自动刷新看板统计
	ui.Effect(func() {
		if a.recordsVersion.Get() > 0 {
			fetchDashboard()
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxWidth(1080),
		s.Padding(24),
		s.Gap(18),
	).Children(func() {
		// 页头
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("数据看板").Style(stylePageTitle)
				ui.Text("OCS 题库的运行概览与大模型解析数据统计。").Style(stylePageSubtitle)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("测试答题").OnClick(func() {
					a.testDialogOpen.Set(true)
				})
				ui.Button("刷新").OnClick(func() {
					fetchDashboard()
					a.triggerRefreshInfo()
				})
			})
		})

		// 未配置回答模型或密钥时的快速引导横幅
		ui.Show(func() bool {
			return a.infoLoaded.Get() && !a.info.Get().AnswerConfigured
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(colorWarnSoft),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Warning),
				s.Radius(10),
				s.Padding(12, 16),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(10),
			).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("尚未完成模型配置").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorWarnText))
					ui.Text("请前往系统设置填入模型服务 API Key 并选择回答模型，之后即可开始答题。").Style(s.FontSize(12), s.TextColor(colorWarnText))
				})
				ui.PrimaryButton("前往配置").OnClick(func() {
					a.Navigate("/settings")
				})
			})
		})

		// 四项指标卡（宽屏 4 列，中等 2 列，窄屏 1 列）
		statCols := func() s.TrackList {
			w := c.Size().Get().Width
			switch {
			case w >= 1060:
				return s.Repeat(4, s.Fr(1))
			case w >= 620:
				return s.Repeat(2, s.Fr(1))
			default:
				return s.Repeat(1, s.Fr(1))
			}
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Columns(statCols),
			s.Gap(14),
		).Children(func() {
			metricCard(
				"今日请求总量",
				func() string {
					if loading.Get() {
						return "-"
					}
					return fmt.Sprintf("%d", dashboard.Get().Stats.Today)
				},
				func() string {
					if loadErr.Get() != "" {
						return "数据加载失败"
					}
					avg := dashboard.Get().Stats.AvgTimeMS
					if avg > 0 {
						return fmt.Sprintf("平均耗时 %d ms", avg)
					}
					return "运行正常"
				},
				func() bool { return loadErr.Get() != "" },
				colorAccentText,
			)
			metricCard(
				"总收录题库",
				func() string {
					if loading.Get() {
						return "-"
					}
					return fmt.Sprintf("%d", dashboard.Get().Stats.Total)
				},
				func() string {
					if loadErr.Get() != "" {
						return "数据加载失败"
					}
					return "包含所有科目的历史题目"
				},
				func() bool { return loadErr.Get() != "" },
				s.LightDark(s.Hex("#6d28d9"), s.Hex("#c4b5fd")),
			)
			metricCard(
				"AI 解析成功率",
				func() string {
					if loading.Get() {
						return "-"
					}
					return fmt.Sprintf("%d%%", dashboard.Get().Stats.SuccessRate)
				},
				func() string {
					if loadErr.Get() != "" {
						return "数据加载失败"
					}
					return "基于大语言模型智能提取"
				},
				func() bool { return loadErr.Get() != "" },
				colorSuccessText,
			)
			metricCard(
				"今日 Token 用量",
				func() string {
					if loading.Get() {
						return "-"
					}
					return formatInt64(dashboard.Get().Stats.TodayTokens)
				},
				func() string {
					if loadErr.Get() != "" {
						return "数据加载失败"
					}
					return "累计 " + formatInt64(dashboard.Get().Stats.TotalTokens) + " tokens"
				},
				func() bool { return loadErr.Get() != "" },
				colorWarnText,
			)
		})

		// OCS 题库配置面板
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(10),
			).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("OCS 题库配置").Style(styleCardTitle)
					ui.Text("复制后在 OCS 脚本全局设置 → 题库配置中粘贴并保存即可。").Style(styleHintText)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Button(func() string {
						if configExpanded.Get() {
							return "收起配置"
						}
						return "展开配置"
					}).OnClick(func() {
						configExpanded.Set(!configExpanded.Peek())
					})
					ui.PrimaryButton("一键复制").Disabled(func() bool {
						return ocsConfig.Get() == ""
					}).OnClick(func() {
						raw := ocsConfig.Peek()
						if raw == "" {
							return
						}
						c.WriteClipboardThen(raw, func(err error) {
							if err != nil {
								showToast(c, "复制失败", "请手动展开并复制配置内容。", true)
								return
							}
							showToast(c, "复制成功", "配置已复制到剪贴板，请前往 OCS 脚本粘贴。", false)
						})
					})
				})
			})

			ui.Show(configExpanded, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Divider()
					ui.Box().Style(
						s.Width(s.Fill),
						s.Background(colorCodeBg),
						s.Radius(8),
						s.Padding(14),
						s.Overflow(s.ScrollX),
					).Children(func() {
						ui.Text(func() string {
							if configErr.Get() != "" {
								return "配置加载失败，请检查服务运行状态。"
							}
							if ocsConfig.Get() == "" {
								return "加载中..."
							}
							return ocsConfig.Get()
						}).Style(styleMono, s.TextColor(colorCodeFg)).Selectable()
					})
					ui.Text("操作路径：打开 OCS 脚本悬浮窗 → 通用 → 全局设置 → 题库配置，解析器选择「默认」，粘贴并保存。").Style(styleHintText)
				})
			})
		})

		// 调用趋势分析图表
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("调用趋势分析").Style(styleCardTitle)
				ui.Text("最近 7 天内的接口请求和处理量趋势").Style(styleHintText)
			})

			ui.Dynamic(func() {
				if loading.Get() {
					ui.Box().Style(s.Width(s.Fill), s.Height(260), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("加载图表数据中...").Style(styleHintText)
					})
					return
				}
				if loadErr.Get() != "" {
					ui.Box().Style(s.Width(s.Fill), s.Height(260), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("图表数据加载失败").Style(s.TextColor(s.Palette.Danger))
					})
					return
				}
				counts := dashboard.Get().DailyCounts
				if len(counts) == 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(260), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("暂无数据").Style(styleHintText)
					})
					return
				}
				renderDailyTrendChart(counts)
			})
		})
	})
}

func metricCard(title string, value func() string, subtitle func() string, isErr func() bool, accent s.Color) {
	ui.Column().Style(styleCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(accent))
		ui.Text(subtitle).Style(
			s.FontSize(12),
			s.TextColor(func() s.Color {
				if isErr() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}),
		)
	})
}

func renderDailyTrendChart(counts []DailyCount) {
	labels := make([]string, len(counts))
	values := make([]float64, len(counts))
	maxVal := 0.0
	for i, item := range counts {
		labels[i] = item.Date
		values[i] = float64(item.Count)
		if values[i] > maxVal {
			maxVal = values[i]
		}
	}
	upper := math.Max(4, math.Ceil(maxVal*1.15))
	xScale := chart.NewBand(labels...).Padding(0.15, 0.08)
	yScale := chart.NewLinear(0, upper).Nice(4)
	yScale.Format = func(v float64) string { return fmt.Sprintf("%.0f", v) }
	yTicks := yScale.Ticks(4)
	xTicks := xScale.Ticks()

	xs := make([]float32, len(counts))
	ys := make([]float32, len(counts))
	for i, v := range values {
		xs[i] = xScale.At(i)
		ys[i] = yScale.At(v)
	}

	chart.Plot(chart.Axes{Left: yTicks, Bottom: xTicks, Gap: 8}, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			t := p.Theme()
			gridColor := t.Border.Alpha(0.55)
			for _, tick := range yTicks {
				py := chart.Y(r, tick.At)
				p.Line(r.X, py, r.X+r.W, py, 1, gridColor)
			}
			accent := t.Accent
			if len(xs) >= 2 {
				p.FillPath(chart.Area(r, xs, nil, ys, chart.CurveMonotone), accent.Alpha(0.18))
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2.5, accent)
			} else if len(xs) == 1 {
				px := chart.X(r, xs[0])
				py := chart.Y(r, ys[0])
				p.Fill(ui.Rect{X: px - 14, Y: py, W: 28, H: r.Y + r.H - py}, accent.Alpha(0.25), 6)
			}
		})
		for i, item := range counts {
			chart.Point(xs[i], ys[i], 10, 10).Style(
				s.Background(s.Palette.Accent),
				s.Radius(5),
				s.BorderWidth(2),
				s.BorderColor(colorCard),
			).Tooltip(fmt.Sprintf("%s：%d 次", item.Date, item.Count))
		}
	}).Label("最近 7 天调用趋势").Style(s.Width(s.Fill), s.Height(280))
}
