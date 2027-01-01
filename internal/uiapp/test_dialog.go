package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type sampleQuestion struct {
	Label   string
	Type    string
	Title   string
	Options string
}

var sampleQuestions = []sampleQuestion{
	{
		Label:   "示例单选题",
		Type:    "single",
		Title:   "在 TCP/IP 协议栈中，下列哪项属于面向连接的可靠传输层协议？",
		Options: "A. TCP\nB. UDP\nC. ICMP\nD. ARP",
	},
	{
		Label:   "示例判断题",
		Type:    "judgement",
		Title:   "HTTPS 协议通过 TLS/SSL 对传输层通信进行加密。",
		Options: "对\n错",
	},
	{
		Label:   "示例多选题",
		Type:    "multiple",
		Title:   "下列哪些属于 HTTP 请求方法？",
		Options: "A. GET\nB. POST\nC. PUT\nD. PING",
	},
}

var questionTypeOptions = []string{"单选题", "多选题", "判断题", "填空题"}

func typeLabelToCode(label string) string {
	switch label {
	case "多选题":
		return "multiple"
	case "判断题":
		return "judgement"
	case "填空题":
		return "completion"
	default:
		return "single"
	}
}

func (a *App) renderTestQuestionDialog(c *ui.Context) {
	qType := ui.NewSignal("单选题")
	qTitle := ui.NewSignal("")
	qOptions := ui.NewSignal("")
	running := ui.NewSignal(false)
	resultAnswer := ui.NewSignal("")
	resultErr := ui.NewSignal("")
	resultElapsed := ui.NewSignal("")

	fillSample := func(sample sampleQuestion) {
		qType.Set(questionTypeLabel(sample.Type))
		qTitle.Set(sample.Title)
		qOptions.Set(sample.Options)
		resultAnswer.Set("")
		resultErr.Set("")
		resultElapsed.Set("")
	}

	runSearch := func() {
		title := strings.TrimSpace(qTitle.Peek())
		if title == "" {
			showToast(c, "请输入题目", "请先输入题目内容或选择一个示例题。", true)
			return
		}
		if running.Peek() {
			return
		}
		req := SearchRequest{
			Title:   title,
			Options: strings.TrimSpace(qOptions.Peek()),
			Type:    typeLabelToCode(qType.Peek()),
		}
		running.Set(true)
		resultAnswer.Set("")
		resultErr.Set("")
		resultElapsed.Set("")
		started := time.Now()
		go func() {
			resp, err := a.client.SearchQuestion(context.Background(), req)
			elapsed := time.Since(started)
			c.Post(func() {
				running.Set(false)
				resultElapsed.Set(fmt.Sprintf("%d ms", elapsed.Milliseconds()))
				a.recordsVersion.Update(func(v int) int { return v + 1 })
				if err != nil {
					resultErr.Set(err.Error())
					return
				}
				resultAnswer.Set(resp.Answer)
			})
		}()
	}

	ui.Dialog(a.testDialogOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(func() s.Length {
				w := c.Size().Get().Width - 32
				if w > 600 {
					w = 600
				}
				if w < 280 {
					w = 280
				}
				return s.Length(w)
			}),
			s.MaxHeight(func() s.Length {
				h := c.Size().Get().Height - 48
				if h < 340 {
					h = 340
				}
				return s.Length(h)
			}),
			s.Background(colorCard),
			s.Radius(14),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Padding(20),
			s.Gap(12),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("测试答题").Style(styleCardTitle)
				ui.Text("直接向本地题库接口发起一次完整答题请求并写入记录。").Style(styleHintText)
			})
			ui.Button("关闭").Disabled(running).OnClick(func() {
				a.testDialogOpen.Set(false)
			})
		})

		ui.Divider()

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Padding(0, 10, 0, 0), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("快速填入：").Style(styleHintText)
				for _, item := range sampleQuestions {
					sample := item
					ui.Button(sample.Label).Style(s.FontSize(12), s.Padding(4, 10)).OnClick(func() {
						fillSample(sample)
					})
				}
			})

			fieldBlock("题型", "", func() {
				ui.Select(qType, questionTypeOptions).Label("测试题型").Style(s.Width(s.Fill))
			})

			fieldBlock("题目内容", "", func() {
				ui.TextArea(qTitle).Lines(2, 4).Placeholder("输入待测试的题干内容...").Label("测试题目").Style(s.Width(s.Fill))
			})

			fieldBlock("选项（可选，每行一个）", "", func() {
				ui.TextArea(qOptions).Lines(3, 5).Placeholder("A. 选项一\nB. 选项二").Label("测试选项").Style(s.Width(s.Fill))
			})

			ui.Show(func() bool { return resultAnswer.Get() != "" || resultErr.Get() != "" }, func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(func() s.Color {
						if resultErr.Get() != "" {
							return colorDangerSoft
						}
						return colorSuccessSoft
					}),
					s.Radius(10),
					s.Padding(12),
					s.Gap(6),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(func() string {
							if resultErr.Get() != "" {
								return "测试失败"
							}
							return "返回答案"
						}).Style(
							s.FontSize(12),
							s.FontWeight(s.Semibold),
							s.TextColor(func() s.Color {
								if resultErr.Get() != "" {
									return colorDangerText
								}
								return colorSuccessText
							}),
						)
						ui.Text(resultElapsed).Style(styleHintText)
					})
					ui.Text(func() string {
						if resultErr.Get() != "" {
							return resultErr.Get()
						}
						return resultAnswer.Get()
					}).Style(
						s.FontSize(14),
						s.FontWeight(s.Semibold),
						s.TextColor(func() s.Color {
							if resultErr.Get() != "" {
								return colorDangerText
							}
							return colorSuccessText
						}),
					).Selectable()
				})
			})
		})

		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Button("查看题库记录").OnClick(func() {
				a.testDialogOpen.Set(false)
				a.Navigate("/records")
			})
			ui.PrimaryButton(func() string {
				if running.Get() {
					return "答题中..."
				}
				return "开始测试"
			}).Disabled(running).OnClick(runSearch)
		})
	})
}
