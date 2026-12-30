package uiapp

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderRecordsPage() {
	c := ui.Current()
	stopped := &atomic.Bool{}
	ui.OnCleanup(func() { stopped.Store(true) })

	page := ui.NewSignal(1)
	resp := ui.NewSignalFunc(RecordsResponse{Pages: 1}, nil)
	loading := ui.NewSignal(true)
	loadErr := ui.NewSignal("")

	selectedID := ui.NewSignal(int64(0))
	detailOpen := ui.NewSignal(false)
	detailData := ui.NewSignalFunc((*RecordDetail)(nil), nil)
	detailLoading := ui.NewSignal(false)
	detailErr := ui.NewSignal("")

	var detailPollCancel func()
	stopDetailPoll := func() {
		if detailPollCancel != nil {
			detailPollCancel()
			detailPollCancel = nil
		}
	}
	ui.OnCleanup(stopDetailPoll)

	fetchRecords := func(p int) {
		go func() {
			data, err := a.client.GetRecords(context.Background(), p, 50)
			if stopped.Load() {
				return
			}
			c.Post(func() {
				if stopped.Load() || page.Peek() != p {
					return
				}
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				if data.Pages < 1 {
					data.Pages = 1
				}
				resp.Set(data)
			})
		}()
	}

	var fetchDetail func(id int64, silent bool)
	fetchDetail = func(id int64, silent bool) {
		if id <= 0 {
			return
		}
		if !silent {
			detailLoading.Set(true)
			detailErr.Set("")
			detailData.Set(nil)
		}
		go func() {
			item, err := a.client.GetRecord(context.Background(), id)
			if stopped.Load() {
				return
			}
			c.Post(func() {
				if stopped.Load() || selectedID.Peek() != id || !detailOpen.Peek() {
					return
				}
				detailLoading.Set(false)
				if err != nil {
					detailErr.Set(err.Error())
					return
				}
				detailErr.Set("")
				copied := item
				detailData.Set(&copied)
				stopDetailPoll()
				if copied.Status == "pending" {
					detailPollCancel = c.After(time.Second, func() {
						if !stopped.Load() && detailOpen.Peek() && selectedID.Peek() == id {
							fetchDetail(id, true)
						}
					})
				}
			})
		}()
	}

	openDetail := func(id int64) {
		if id <= 0 {
			return
		}
		stopDetailPoll()
		selectedID.Set(id)
		detailOpen.Set(true)
		fetchDetail(id, false)
	}

	closeDetail := func() {
		stopDetailPoll()
		detailOpen.Set(false)
		selectedID.Set(0)
	}

	fetchRecords(1)
	if !a.disablePolling {
		stopPoll := scheduleRepeating(c, a.refreshInterval, stopped, func() {
			fetchRecords(page.Peek())
		})
		ui.OnCleanup(stopPoll)
	}

	// 监听弹窗关闭时清理轮询
	ui.Effect(func() {
		if !detailOpen.Get() {
			stopDetailPoll()
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxWidth(1140),
		s.Padding(24),
		s.Gap(18),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text("题库运行记录").Style(stylePageTitle)
				ui.Text("实时查看每一次的大模型解析请求与状态，点击记录查看详情。").Style(stylePageSubtitle)
			})
			ui.Button("刷新").OnClick(func() {
				fetchRecords(page.Peek())
			})
		})

		// 记录列表卡片
		ui.Column().Style(styleCard, s.Width(s.Fill), s.Padding(0), s.Gap(0), s.Overflow(s.Clip)).Children(func() {
			// 表头
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Tracks(s.Fixed(64), s.Fr(3), s.Fixed(86), s.Fr(2), s.Fixed(164))),
				s.Background(colorSubtle),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border),
				s.Padding(12, 16),
				s.Gap(12),
			).Children(func() {
				for _, col := range []string{"ID", "题目", "题型", "解析结果", "请求时间"} {
					ui.Text(col).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				}
			})

			ui.Dynamic(func() {
				if loading.Get() {
					ui.Box().Style(s.Width(s.Fill), s.Height(180), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("加载数据中...").Style(styleHintText)
					})
					return
				}
				if loadErr.Get() != "" {
					ui.Box().Style(s.Width(s.Fill), s.Height(180), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("加载失败: " + loadErr.Get()).Style(s.TextColor(s.Palette.Danger))
					})
					return
				}
				items := resp.Get().Records
				if len(items) == 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(180), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("暂无题库记录").Style(styleHintText)
					})
					return
				}
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for i, rec := range items {
						record := rec
						borderBottom := float32(1)
						if i == len(items)-1 {
							borderBottom = 0
						}
						titleText := record.ProcessedTitle
						if titleText == "" {
							titleText = "(空)"
						}
						ui.Box().Style(
							s.Width(s.Fill),
							s.Columns(s.Tracks(s.Fixed(64), s.Fr(3), s.Fixed(86), s.Fr(2), s.Fixed(164))),
							s.Align(s.Center),
							s.Padding(12, 16),
							s.Gap(12),
							s.BorderWidth(0, 0, borderBottom, 0),
							s.BorderColor(s.Palette.Border),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							openDetail(record.ID)
						}).Children(func() {
							ui.Text(fmt.Sprintf("%d", record.ID)).Style(styleMono, s.TextColor(s.Palette.TextMuted))
							ui.Text(titleText).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true))
							ui.Row().Style(s.Align(s.Center)).Children(func() {
								pillBadge(questionTypeLabel(record.Type), colorSubtle, s.Palette.Text)
							})
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
								if record.Status == "pending" {
									ui.Text("处理中...").Style(s.FontSize(12), s.Italic(true), s.TextColor(s.Palette.TextMuted))
								} else {
									ans := record.Answer
									if ans == "" {
										ans = "未返回有效答案"
									}
									if isErrorAnswer(record.Status, record.Answer) {
										pillBadge(ans, colorDangerSoft, colorDangerText)
									} else {
										pillBadge(ans, colorSuccessSoft, colorSuccessText)
									}
									if record.RetryCount > 0 {
										pillBadge(fmt.Sprintf("重试 %d 次", record.RetryCount), colorWarnSoft, colorWarnText)
									}
								}
							})
							ui.Text(formatTimestamp(record.Timestamp)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
						})
					}
				})
			})
		})

		// 分页控制
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				r := resp.Get()
				return fmt.Sprintf("共 %d 条记录 · 第 %d / %d 页", r.Total, page.Get(), max(1, r.Pages))
			}).Style(styleHintText)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("上一页").Disabled(func() bool {
					return page.Get() <= 1
				}).OnClick(func() {
					if page.Peek() > 1 {
						next := page.Peek() - 1
						page.Set(next)
						loading.Set(true)
						fetchRecords(next)
					}
				})
				ui.Button("下一页").Disabled(func() bool {
					return page.Get() >= max(1, resp.Get().Pages)
				}).OnClick(func() {
					if page.Peek() < resp.Peek().Pages {
						next := page.Peek() + 1
						page.Set(next)
						loading.Set(true)
						fetchRecords(next)
					}
				})
			})
		})

		// 题目解析详情弹窗
		ui.Dialog(detailOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(func() s.Length {
					w := c.Size().Get().Width - 32
					if w > 640 {
						w = 640
					}
					if w < 280 {
						w = 280
					}
					return s.Length(w)
				}),
				s.MaxHeight(func() s.Length {
					h := c.Size().Get().Height - 48
					if h < 320 {
						h = 320
					}
					return s.Length(h)
				}),
				s.Background(colorCard),
				s.Radius(14),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Padding(20),
				s.Gap(14),
			)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("题目解析详情").Style(styleCardTitle)
					ui.Text(func() string {
						return fmt.Sprintf("记录编号：%d", selectedID.Get())
					}).Style(styleMono, s.TextColor(s.Palette.TextMuted))
				})
				ui.Button("关闭").OnClick(closeDetail)
			})

			ui.Divider()

			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(14)).Children(func() {
				ui.Dynamic(func() {
					if detailLoading.Get() {
						ui.Text("正在加载详情...").Style(styleHintText)
						return
					}
					if detailErr.Get() != "" {
						ui.Text("加载详情失败: " + detailErr.Get()).Style(s.TextColor(s.Palette.Danger))
						return
					}
					item := detailData.Get()
					if item == nil {
						return
					}
					a.renderRecordDetailBody(c, item)
				})
			})
		})
	})
}

func (a *App) renderRecordDetailBody(c *ui.Context, item *RecordDetail) {
	// 完整题目
	detailSection("完整题目", func() {
		title := item.ProcessedTitle
		if title == "" {
			title = "(空)"
		}
		ui.Box().Style(styleSectionCard, s.Width(s.Fill)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.LineHeight(1.5)).Selectable()
		})
	})

	// 题目选项
	if item.ProcessedOptions != "" {
		detailSection("题目选项", func() {
			ui.Box().Style(styleSectionCard, s.Width(s.Fill)).Children(func() {
				ui.Text(item.ProcessedOptions).Style(s.FontSize(13), s.LineHeight(1.5)).Selectable()
			})
		})
	}

	// 图片预览
	if len(item.Images) > 0 {
		detailSection("图片", func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, img := range item.Images {
					info := img
					ui.Row().Style(styleSectionCard, s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						if info.Src != "" {
							a.renderRemoteThumbnail(c, info.Src)
						}
						desc := info.Description
						if desc == "" {
							desc = info.URL
						}
						color := s.Palette.TextMuted
						if info.Status == "failed" {
							color = s.Palette.Danger
						}
						ui.Text(desc).Style(s.FontSize(12), s.TextColor(color), s.Grow(1), s.MinWidth(0)).Selectable()
					})
				}
			})
		})
	}

	// 大模型提取答案
	detailSection("大模型提取答案", func() {
		ansText := item.Answer
		if item.Status == "pending" {
			ansText = "处理中..."
		} else if ansText == "" {
			ansText = "未返回有效答案"
		}
		bg, fg := colorSuccessSoft, colorSuccessText
		if item.Status != "pending" && isErrorAnswer(item.Status, item.Answer) {
			bg, fg = colorDangerSoft, colorDangerText
		}
		ui.Box().Style(
			s.Width(s.Fill),
			s.Background(bg),
			s.Radius(10),
			s.Padding(14),
		).Children(func() {
			ui.Text(ansText).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fg)).Selectable()
		})
	})

	// Agent 提示
	if item.AgentError != "" {
		detailSection("Agent 提示", func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Background(colorWarnSoft),
				s.Radius(10),
				s.Padding(12),
			).Children(func() {
				ui.Text(item.AgentError).Style(s.FontSize(12), s.TextColor(colorWarnText)).Selectable()
			})
		})
	}

	// 作答与重试记录
	showAttempts := len(item.Attempts) > 1
	if !showAttempts {
		for _, att := range item.Attempts {
			if att.Status != "ok" {
				showAttempts = true
				break
			}
		}
	}
	if showAttempts {
		detailSection("作答与重试记录", func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, att := range item.Attempts {
					attempt := att
					ui.Column().Style(styleSectionCard, s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(fmt.Sprintf("第 %d 次", attempt.Attempt)).Style(s.FontSize(12), s.FontWeight(s.Semibold))
								pillBadge(attemptStageLabel(attempt.Stage), colorCard, s.Palette.Text)
								switch attempt.Status {
								case "ok":
									pillBadge(attemptStatusLabel(attempt.Status), colorSuccessSoft, colorSuccessText)
								case "invalid":
									pillBadge(attemptStatusLabel(attempt.Status), colorWarnSoft, colorWarnText)
								default:
									pillBadge(attemptStatusLabel(attempt.Status), colorDangerSoft, colorDangerText)
								}
							})
							ui.Text(fmt.Sprintf("%d ms", attempt.LatencyMS)).Style(styleHintText)
						})
						if attempt.Error != "" {
							ui.Text(attempt.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
						}
						if attempt.Status == "ok" && attempt.Answer != "" {
							ui.Text("采纳答案：" + attempt.Answer).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colorSuccessText)).Selectable()
						}
						if attempt.Status != "ok" && attempt.RawContent != "" {
							ui.Box().Style(s.Width(s.Fill), s.Background(colorCodeBg), s.Radius(6), s.Padding(8)).Children(func() {
								ui.Text(attempt.RawContent).Style(styleMono, s.TextColor(colorCodeFg)).Selectable()
							})
						}
					})
				}
			})
		})
	}

	// 模型调用明细
	if len(item.Calls) > 0 {
		detailSection("模型调用", func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, callItem := range item.Calls {
					call := callItem
					ui.Column().Style(styleSectionCard, s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								pillBadge(callSlotLabel(call.Slot), colorCard, s.Palette.Text)
								ui.Text(call.Model).Style(styleMono, s.TextColor(s.Palette.TextMuted))
							})
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(fmt.Sprintf("Token %d / %d", call.PromptTokens, call.CompletionTokens)).Style(styleHintText)
								ui.Text(fmt.Sprintf("%d ms", call.LatencyMS)).Style(styleHintText)
								if call.Status == "error" {
									ui.Text("失败").Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
								}
							})
						})
						if call.Status == "error" && call.Error != "" {
							ui.Text(call.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
						}
					})
				}
			})
		})
	}

	// 推理过程
	if item.Reasoning != "" {
		detailSection("推理过程", func() {
			ui.Box().Style(s.Width(s.Fill), s.Background(colorCodeBg), s.Radius(8), s.Padding(12)).Children(func() {
				ui.Text(item.Reasoning).Style(styleMono, s.TextColor(colorCodeFg)).Selectable()
			})
		})
	}

	// 原始返回
	if item.RawContent != "" {
		detailSection("原始返回", func() {
			ui.Box().Style(s.Width(s.Fill), s.Background(colorCodeBg), s.Radius(8), s.Padding(12)).Children(func() {
				ui.Text(item.RawContent).Style(styleMono, s.TextColor(colorCodeFg)).Selectable()
			})
		})
	}
}

func (a *App) renderRemoteThumbnail(c *ui.Context, src string) {
	stopped := &atomic.Bool{}
	ui.OnCleanup(func() { stopped.Store(true) })
	bmp := ui.NewSignalFunc((*ui.Bitmap)(nil), nil)
	go func() {
		raw, err := a.client.FetchBytes(context.Background(), src)
		if err != nil || stopped.Load() {
			return
		}
		decoded, err := ui.DecodeBitmap(raw)
		if err != nil || stopped.Load() {
			return
		}
		c.Post(func() {
			if !stopped.Load() {
				bmp.Set(decoded)
			}
		})
	}()
	ui.Show(func() bool { return bmp.Get() != nil }, func() {
		ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(s.Width(64), s.Height(64), s.Radius(6))
	})
}

func detailSection(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(title).Style(styleFieldLabel)
		body()
	})
}
