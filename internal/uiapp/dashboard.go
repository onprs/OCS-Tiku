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
		s.MaxWidth(pageMaxWidth),
		s.Shrink(0),
		a.pagePadding(c),
		s.Gap(16),
	).Children(func() {
		// 页头
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text("数据看板").Style(stylePageTitle)
				ui.Text("OCS 题库的运行概览与大模型解析数据统计。").Style(stylePageSubtitle)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				iconActionButton(iconPlay, "测试答题", false, func() {
					a.testDialogOpen.Set(true)
				})
				iconActionButton(iconRefresh, "刷新", false, func() {
					fetchDashboard()
					a.triggerRefreshInfo()
				})
			})
		})

		// 未配置回答模型或密钥时的克制引导提示条
		ui.Show(func() bool {
			return a.infoLoaded.Get() && !a.info.Get().AnswerConfigured
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(colorCard),
				s.BorderWidth(1),
				s.BorderColor(colorBorder),
				s.Radius(10),
				s.Padding(12, 16, 12, 12),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(12),
				ui.Animate(trPanel),
				s.Enter(s.Opacity(0), s.Y(-6)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(220)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(34), s.Radius(2), s.Background(s.Palette.Warning), s.Shrink(0))
					ui.Box().Style(
						s.Width(32),
						s.Height(32),
						s.Radius(8),
						s.Background(colorWarnSoft),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shrink(0),
					).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(16), s.Height(16), s.TextColor(colorWarnText))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("尚未完成模型配置").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
						ui.Text("前往系统设置填入模型服务 API Key 并选择回答模型，即可开始答题。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})
				ui.PrimaryButton("前往配置").OnClick(func() {
					a.Navigate("/settings")
				})
			})
		})

		// 四项指标卡（按实际内容区宽度自适应 4 / 2 / 1 列）
		statCols := func() s.TrackList {
			cw := a.contentWidth(c)
			switch {
			case cw >= 820:
				return s.Repeat(4, s.Fr(1))
			case cw >= 520:
				return s.Repeat(2, s.Fr(1))
			default:
				return s.Repeat(1, s.Fr(1))
			}
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Columns(statCols),
			s.Gap(12),
		).Children(func() {
			metricCard(
				"今日请求总量",
				iconActivity,
				colorAccentSoft,
				colorAccentText,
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
			)
			metricCard(
				"总收录题库",
				iconDatabase,
				colorSubtle,
				s.Palette.TextMuted,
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
			)
			metricCard(
				"AI 解析成功率",
				iconCheckCircle,
				colorSuccessSoft,
				colorSuccessText,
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
			)
			metricCard(
				"今日 Token 用量",
				iconSpark,
				colorWarnSoft,
				colorWarnText,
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
			)
		})

		// OCS 题库配置面板（带旋转箭头与平滑展开/收起过渡）
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(10),
			).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(200)).Children(func() {
					ui.Text("OCS 题库配置").Style(styleCardTitle)
					ui.Text("复制后在 OCS 脚本全局设置 → 题库配置中粘贴并保存即可。").Style(styleHintText)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Row().Style(
						s.Align(s.Center),
						s.Gap(5),
						s.Padding(7, 12),
						s.Radius(7),
						s.Background(s.Palette.Surface),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						s.Pressed(s.Scale(0.97)),
						ui.Animate(trHover),
					).Role(ui.RoleButton).Label(func() string {
						if configExpanded.Get() {
							return "收起配置"
						}
						return "展开配置"
					}).OnClick(func() {
						configExpanded.Set(!configExpanded.Peek())
					}).Children(func() {
						ui.Text(func() string {
							if configExpanded.Get() {
								return "收起配置"
							}
							return "展开配置"
						}).Style(s.FontSize(13), s.FontWeight(s.Medium))
						ui.Icon(iconChevronDown).Style(
							s.Width(14),
							s.Height(14),
							s.TextColor(s.Palette.TextMuted),
							s.Rotate(func() float32 {
								if configExpanded.Get() {
									return 180
								}
								return 0
							}),
							ui.Animate(trSnappy),
						)
					})
					iconActionButton(iconCopy, "一键复制", true, func() {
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
					}).Disabled(func() bool {
						return ocsConfig.Get() == ""
					})
				})
			})

			ui.Show(configExpanded, func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Gap(8),
					s.Overflow(s.Clip),
					ui.Animate(trPanel),
					s.Enter(s.Opacity(0), s.Y(-6)),
					s.Exit(s.Opacity(0), s.Y(-4)),
				).Children(func() {
					ui.Divider()
					ui.Box().Style(
						s.Width(s.Fill),
						s.MinWidth(0),
						s.Background(colorCodeBg),
						s.BorderWidth(1),
						s.BorderColor(colorBorder),
						s.Radius(8),
						s.Padding(12, 14),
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

		// 调用趋势分析图表（紧凑一屏完整展示）
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("调用趋势分析").Style(styleCardTitle)
				ui.Text("最近 7 天内的接口请求和处理量趋势").Style(styleHintText)
			})

			chartHeight := func() s.Length {
				if c.Size().Get().Height >= 860 {
					return 270
				}
				return 215
			}

			ui.Dynamic(func() {
				if loading.Get() {
					ui.Box().Style(s.Width(s.Fill), s.Height(chartHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("加载图表数据中...").Style(styleHintText)
					})
					return
				}
				if loadErr.Get() != "" {
					ui.Box().Style(s.Width(s.Fill), s.Height(chartHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("图表数据加载失败").Style(s.TextColor(s.Palette.Danger))
					})
					return
				}
				counts := dashboard.Get().DailyCounts
				if len(counts) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Height(chartHeight), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						ui.Box().Style(
							s.Width(44),
							s.Height(44),
							s.Radius(12),
							s.Background(colorSubtle),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Icon(iconChartEmpty).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
						})
						ui.Text("暂无趋势数据").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
						ui.Text("开始答题或点击上方「测试答题」后将在此绘制调用趋势").Style(styleHintText)
					})
					return
				}
				renderDailyTrendChart(counts, chartHeight)
			})
		})
	})
}

func metricCard(title string, icon *ui.SVG, iconBg, iconFg s.Color, value func() string, subtitle func() string, isErr func() bool) {
	ui.Column().Style(styleInteractiveCard, s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
			ui.Box().Style(
				s.Width(28),
				s.Height(28),
				s.Radius(8),
				s.Background(iconBg),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(iconFg))
			})
		})
		ui.Text(value).Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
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

func renderDailyTrendChart(counts []DailyCount, chartHeight func() s.Length) {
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
			gridColor := t.Border.Alpha(0.45)
			for _, tick := range yTicks {
				py := chart.Y(r, tick.At)
				p.Line(r.X, py, r.X+r.W, py, 1, gridColor)
			}
			accent := t.Accent
			if len(xs) >= 2 {
				p.FillPath(chart.Area(r, xs, nil, ys, chart.CurveMonotone), accent.Alpha(0.15))
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2.2, accent)
			} else if len(xs) == 1 {
				px := chart.X(r, xs[0])
				py := chart.Y(r, ys[0])
				p.Fill(ui.Rect{X: px - 14, Y: py, W: 28, H: r.Y + r.H - py}, accent.Alpha(0.22), 6)
			}
		})
		for i, item := range counts {
			chart.Point(xs[i], ys[i], 9, 9).Style(
				s.Background(s.Palette.Accent),
				s.Radius(5),
				s.BorderWidth(2),
				s.BorderColor(colorCard),
				s.Hover(s.Scale(1.35)),
				ui.Animate(trSnappy),
			).Tooltip(fmt.Sprintf("%s：%d 次", item.Date, item.Count))
		}
	}).Label("最近 7 天调用趋势").Style(s.Width(s.Fill), s.Height(chartHeight))
}
