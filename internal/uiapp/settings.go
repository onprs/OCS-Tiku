package uiapp

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var serviceIDRegex = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func (a *App) renderSettingsPage() {
	c := ui.Current()
	stopped := &atomic.Bool{}
	ui.OnCleanup(func() { stopped.Store(true) })

	settings := ui.NewSignalFunc((*SettingsData)(nil), nil)
	loading := ui.NewSignal(true)
	loadErr := ui.NewSignal("")
	selectedTab := ui.NewSignal(0)

	reload := func() {
		a.triggerRefreshInfo()
		go func() {
			data, err := a.client.GetSettings(context.Background())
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
				copied := data
				settings.Set(&copied)
			})
		}()
	}
	reload()

	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxWidth(pageMaxWidth),
		s.Shrink(0),
		a.pagePadding(c),
		s.Gap(16),
	).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("系统设置").Style(stylePageTitle)
			ui.Text("管理模型服务、选择答题模型并调整答题与监听参数。").Style(stylePageSubtitle)
		})

		ui.Dynamic(func() {
			if loading.Get() {
				ui.Text("加载配置中...").Style(styleHintText)
				return
			}
			if loadErr.Get() != "" || settings.Get() == nil {
				ui.Text("加载配置失败: " + loadErr.Get()).Style(s.TextColor(s.Palette.Danger))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				ui.Tabs(selectedTab, "模型服务", "答题模型", "答题设置", "服务设置")
				ui.TabPanels(
					selectedTab,
					func() { a.renderServicesTab(c, settings, reload) },
					func() { a.renderModelsTab(c, settings, reload) },
					func() { a.renderAnswerTab(c, settings, reload) },
					func() { a.renderServerTab(c) },
				).Style(s.Width(s.Fill))
			})
		})
	})
}

func availableServiceID(base string, services map[string]ServiceConfig) string {
	id := base
	for suffix := 2; ; suffix++ {
		if _, exists := services[id]; !exists {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, suffix)
	}
}

func protocolLabelOf(protocols []ProtocolInfo, id string) string {
	for _, p := range protocols {
		if p.ID == id {
			return p.Label
		}
	}
	return id
}

func protocolIDOf(protocols []ProtocolInfo, label string) string {
	for _, p := range protocols {
		if p.Label == label {
			return p.ID
		}
	}
	return label
}

func (a *App) renderServicesTab(c *ui.Context, settingsSig *ui.Signal[*SettingsData], onSaved func()) {
	editingID := ui.NewSignal("")
	creating := ui.NewSignal(false)
	saving := ui.NewSignal(false)

	confirmDeleteOpen := ui.NewSignal(false)
	pendingDeleteID := ui.NewSignal("")
	pendingDeleteName := ui.NewSignal("")

	formID := ui.NewSignal("")
	formName := ui.NewSignal("")
	formProtocolLabel := ui.NewSignal("")
	formBaseURL := ui.NewSignal("")
	formAPIKey := ui.NewSignal("")
	formVendor := ui.NewSignal("")

	startCreate := func(tpl *ServiceTemplate) {
		data := settingsSig.Peek()
		if data == nil {
			return
		}
		creating.Set(true)
		editingID.Set("")
		baseID := "service"
		defaultProto := ""
		if len(data.Protocols) > 0 {
			defaultProto = data.Protocols[0].ID
		}
		if tpl != nil {
			baseID = tpl.ID
			formName.Set(tpl.Name)
			formProtocolLabel.Set(protocolLabelOf(data.Protocols, tpl.Protocol))
			formBaseURL.Set(tpl.BaseURL)
			formVendor.Set(tpl.Vendor)
		} else {
			formName.Set("")
			formProtocolLabel.Set(protocolLabelOf(data.Protocols, defaultProto))
			formBaseURL.Set("")
			formVendor.Set("")
		}
		formID.Set(availableServiceID(baseID, data.Services))
		formAPIKey.Set("")
	}

	startEdit := func(id string, svc ServiceConfig) {
		data := settingsSig.Peek()
		if data == nil {
			return
		}
		creating.Set(false)
		editingID.Set(id)
		formID.Set(id)
		formName.Set(svc.Name)
		formProtocolLabel.Set(protocolLabelOf(data.Protocols, svc.Protocol))
		formBaseURL.Set(svc.BaseURL)
		formAPIKey.Set(svc.APIKey)
		formVendor.Set(svc.Vendor)
	}

	cancelForm := func() {
		creating.Set(false)
		editingID.Set("")
	}

	submitForm := func(targetID string, isCreate bool) {
		data := settingsSig.Peek()
		if data == nil || saving.Peek() {
			return
		}
		targetID = strings.TrimSpace(targetID)
		if !serviceIDRegex.MatchString(targetID) {
			showToast(c, "服务标识无效", "请使用字母或数字开头，最多 64 位，可包含点、下划线和连字符。", true)
			return
		}
		if isCreate {
			if _, exists := data.Services[targetID]; exists {
				showToast(c, "服务标识已存在", "请使用其他标识。", true)
				return
			}
		}
		svc := ServiceConfig{
			Name:     strings.TrimSpace(formName.Peek()),
			Protocol: protocolIDOf(data.Protocols, formProtocolLabel.Peek()),
			BaseURL:  strings.TrimSpace(formBaseURL.Peek()),
			APIKey:   strings.TrimSpace(formAPIKey.Peek()),
			Vendor:   strings.TrimSpace(formVendor.Peek()),
		}
		saving.Set(true)
		go func() {
			var err error
			if isCreate {
				err = a.client.CreateService(context.Background(), targetID, svc)
			} else {
				err = a.client.UpdateService(context.Background(), targetID, svc)
			}
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showToast(c, "保存失败", err.Error(), true)
					return
				}
				showToast(c, "保存成功", "服务配置已更新。", false)
				cancelForm()
				onSaved()
			})
		}()
	}

	askDeleteService := func(id, name string) {
		pendingDeleteID.Set(id)
		if name == "" {
			name = id
		}
		pendingDeleteName.Set(name)
		confirmDeleteOpen.Set(true)
	}

	confirmDelete := func() {
		id := pendingDeleteID.Peek()
		if id == "" {
			return
		}
		go func() {
			err := a.client.DeleteService(context.Background(), id)
			c.Post(func() {
				if err != nil {
					showToast(c, "删除失败", err.Error(), true)
					return
				}
				if editingID.Peek() == id {
					cancelForm()
				}
				showToast(c, "已删除", "服务配置已移除。", false)
				onSaved()
			})
		}()
	}

	renderForm := func(askID bool, targetID string, isCreate bool) {
		data := settingsSig.Peek()
		protoLabels := make([]string, 0, len(data.Protocols))
		for _, p := range data.Protocols {
			protoLabels = append(protoLabels, p.Label)
		}
		formCols := func() s.TrackList {
			if a.contentWidth(c) >= 620 {
				return s.Repeat(2, s.Fr(1))
			}
			return s.Repeat(1, s.Fr(1))
		}
		ui.Column().Style(
			styleSectionCard,
			s.Width(s.Fill),
			s.Gap(10),
			ui.Animate(trPanel),
			s.Enter(s.Opacity(0), s.Y(-6)),
			s.Exit(s.Opacity(0), s.Y(-4)),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Columns(formCols), s.Gap(12)).Children(func() {
				if askID {
					fieldBlock("服务标识", "", func() {
						ui.TextInput(formID).MaxLength(64).Label("服务标识").Style(s.Width(s.Fill), styleMono)
					})
				}
				fieldBlock("名称", "", func() {
					ui.TextInput(formName).Label("名称").Placeholder("我的服务").Style(s.Width(s.Fill))
				})
				fieldBlock("协议", "", func() {
					ui.Select(formProtocolLabel, protoLabels).Label("协议").Style(s.Width(s.Fill))
				})
				fieldBlock("厂商标识（可选）", "用于推断模型能力。", func() {
					ui.TextInput(formVendor).Label("厂商标识").Placeholder("deepseek").Style(s.Width(s.Fill), styleMono)
				})
				fieldBlock("服务地址", "", func() {
					ui.TextInput(formBaseURL).Label("服务地址").Placeholder("https://api.example.com/v1").Style(s.Width(s.Fill), styleMono)
				})
				fieldBlock("API Key", "", func() {
					ui.TextInput(formAPIKey).Password(true).Placeholder("sk-...").Label("API Key").Style(s.Width(s.Fill), styleMono)
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button("取消").Disabled(saving).OnClick(cancelForm)
				ui.PrimaryButton(func() string {
					if saving.Get() {
						return "保存中..."
					}
					return "保存"
				}).Disabled(saving).OnClick(func() {
					id := targetID
					if askID {
						id = formID.Peek()
					}
					submitForm(id, isCreate)
				})
			})
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		// 已配置的服务卡片
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("已配置的服务").Style(styleCardTitle)
				ui.Text("服务包含协议、端点与密钥，供答题模型引用。").Style(styleHintText)
			})
			ui.Dynamic(func() {
				data := settingsSig.Get()
				if data == nil || len(data.Services) == 0 {
					ui.Text("尚未配置任何服务。").Style(styleHintText)
					return
				}
				ids := make([]string, 0, len(data.Services))
				for id := range data.Services {
					ids = append(ids, id)
				}
				sort.Strings(ids)
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					for _, sid := range ids {
						id := sid
						svc := data.Services[id]
						title := svc.Name
						if title == "" {
							title = id
						}
						urlText := svc.BaseURL
						if urlText == "" {
							urlText = "使用默认端点"
						}
						ui.Column().Style(
							s.Width(s.Fill),
							s.BorderWidth(1),
							s.BorderColor(colorBorder),
							s.Radius(10),
							s.Padding(14),
							s.Gap(10),
							s.Hover(s.BorderColor(colorBorderHover)),
							ui.Animate(trHover),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
								ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(200)).Children(func() {
									ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
										ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
										pillBadge(protocolLabelOf(data.Protocols, svc.Protocol), colorSubtle, s.Palette.TextMuted).Style(s.Shrink(0))
										ui.Text(id).Style(styleMono, s.TextColor(s.Palette.TextMuted))
										if svc.Protocol != "ollama-chat" && strings.TrimSpace(svc.APIKey) == "" {
											pillBadge("未填密钥", colorWarnSoft, colorWarnText).Style(s.Shrink(0))
										}
									})
									ui.Text(urlText).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
								})
								ui.Row().Style(s.Gap(8), s.Shrink(0)).Children(func() {
									ui.Button("编辑").OnClick(func() { startEdit(id, svc) })
									ui.Button("删除").Style(s.TextColor(s.Palette.Danger)).OnClick(func() { askDeleteService(id, title) })
								})
							})
							ui.Show(func() bool { return editingID.Get() == id }, func() {
								renderForm(false, id, false)
							})
						})
					}
				})
			})
		})

		// 添加服务卡片
		ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("添加服务").Style(styleCardTitle)
				ui.Text("从常用厂商中选择，或自行填写任意兼容端点。").Style(styleHintText)
			})
			ui.Show(func() bool { return !creating.Get() }, func() {
				ui.Dynamic(func() {
					data := settingsSig.Get()
					if data == nil {
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
							for _, item := range data.Templates {
								tpl := item
								ui.Button(tpl.Name).Style(s.FontSize(12), s.Padding(6, 10)).OnClick(func() {
									startCreate(&tpl)
								})
							}
						})
						ui.Row().Children(func() {
							ui.Button("自定义服务").OnClick(func() { startCreate(nil) })
						})
					})
				})
			}, func() {
				renderForm(true, "", true)
			})
		})

		// 删除二次确认对话框
		ui.AlertDialog(
			confirmDeleteOpen,
			func() string { return "删除服务「" + pendingDeleteName.Get() + "」？" },
			"删除后该服务的配置与密钥将被移除，正在被答题模型引用的服务无法删除。",
			ui.AlertButton{Label: "取消"},
			ui.AlertButton{Label: "确认删除", Destructive: true, OnClick: confirmDelete},
		)
	})
}

var capOptions = []string{"自动识别", "支持", "不支持"}

func capToLabel(v string) string {
	switch v {
	case "on":
		return "支持"
	case "off":
		return "不支持"
	default:
		return "自动识别"
	}
}

func labelToCap(label string) string {
	switch label {
	case "支持":
		return "on"
	case "不支持":
		return "off"
	default:
		return "auto"
	}
}

func (a *App) renderModelsTab(c *ui.Context, settingsSig *ui.Signal[*SettingsData], onSaved func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		a.renderModelCard(c, "answer", "回答模型", "负责作答的模型。标注支持图片时会直接接收题目中的图片。", false, settingsSig, onSaved)
		a.renderModelCard(c, "caption", "图片转述模型", "可选的辅助模型。当回答模型不支持图片时，用它把图片转换为文字描述。", true, settingsSig, onSaved)
		a.renderCatalogCard(c, settingsSig, onSaved)
	})
}

func (a *App) renderModelCard(c *ui.Context, kind, title, description string, optional bool, settingsSig *ui.Signal[*SettingsData], onSaved func()) {
	stopped := &atomic.Bool{}
	ui.OnCleanup(func() { stopped.Store(true) })

	data := settingsSig.Peek()
	initial := data.Answer.Answer
	if kind == "caption" {
		initial = data.Answer.Caption
	}

	noneLabel := "（未选择）"
	if optional {
		noneLabel = "（不启用）"
	}

	serviceLabelFor := func(d *SettingsData, id string) string {
		if id == "" {
			return noneLabel
		}
		if d != nil {
			if svc, ok := d.Services[id]; ok && svc.Name != "" {
				return fmt.Sprintf("%s (%s)", svc.Name, id)
			}
		}
		return id
	}

	parseServiceID := func(d *SettingsData, label string) string {
		if label == "" || label == noneLabel {
			return ""
		}
		if d != nil {
			for id := range d.Services {
				if serviceLabelFor(d, id) == label || id == label {
					return id
				}
			}
		}
		return label
	}

	serviceID := ui.NewSignal(initial.Service)
	serviceLabel := ui.NewSignal(serviceLabelFor(data, initial.Service))
	modelName := ui.NewSignal(initial.Model)
	visionLabel := ui.NewSignal(capToLabel(initial.Vision))
	toolCallLabel := ui.NewSignal(capToLabel(initial.ToolCall))
	reasoningEffort := ui.NewSignal(func() string {
		if initial.ReasoningEffort != "" {
			return initial.ReasoningEffort
		}
		return "max"
	}())

	candidates := ui.NewSignalFunc([]string{}, nil)
	loadedVendor := ""
	previewCap := ui.NewSignalFunc((*Capability)(nil), nil)
	saving := ui.NewSignal(false)
	testing := ui.NewSignal(false)

	buildDraft := func() ModelConfig {
		d := settingsSig.Peek()
		sid := serviceID.Peek()
		cfg := ModelConfig{
			Service:  sid,
			Model:    strings.TrimSpace(modelName.Peek()),
			Vision:   labelToCap(visionLabel.Peek()),
			ToolCall: labelToCap(toolCallLabel.Peek()),
		}
		if d != nil && d.Services[sid].Vendor == "deepseek" {
			cfg.ReasoningEffort = reasoningEffort.Peek()
		}
		return cfg
	}

	loadCandidates := func(vendor string) {
		if vendor == "" {
			if loadedVendor == "" {
				return
			}
			loadedVendor = ""
			c.Post(func() {
				if !stopped.Load() && loadedVendor == "" {
					candidates.Set([]string{})
				}
			})
			return
		}
		if vendor == loadedVendor {
			return
		}
		loadedVendor = vendor
		go func() {
			entries, err := a.client.GetModelList(context.Background(), vendor)
			if err != nil || stopped.Load() {
				return
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				parts := strings.SplitN(e.ID, "/", 2)
				if len(parts) == 2 && parts[1] != "" {
					names = append(names, parts[1])
				} else if e.ID != "" {
					names = append(names, e.ID)
				}
			}
			c.Post(func() {
				if !stopped.Load() && loadedVendor == vendor {
					candidates.Set(names)
				}
			})
		}()
	}

	// 服务重命名或刷新时保持下拉标签同步，并加载候选模型
	ui.Effect(func() {
		d := settingsSig.Get()
		sid := serviceID.Get()
		wantLabel := serviceLabelFor(d, sid)
		if serviceLabel.Peek() != wantLabel {
			c.Post(func() {
				if !stopped.Load() && serviceID.Peek() == sid {
					serviceLabel.Set(wantLabel)
				}
			})
		}
		vendor := ""
		if d != nil {
			vendor = d.Services[sid].Vendor
		}
		loadCandidates(vendor)
	})

	clearPreview := func() { previewCap.Set(nil) }

	checkCap := func() {
		draft := buildDraft()
		if draft.Service == "" || draft.Model == "" {
			return
		}
		go func() {
			capVal, err := a.client.GetCapability(context.Background(), draft)
			if stopped.Load() {
				return
			}
			c.Post(func() {
				if stopped.Load() {
					return
				}
				if err != nil {
					previewCap.Set(nil)
					showToast(c, "查询失败", err.Error(), true)
					return
				}
				copied := capVal
				previewCap.Set(&copied)
			})
		}()
	}

	runTest := func() {
		draft := buildDraft()
		if draft.Model == "" || testing.Peek() || saving.Peek() {
			return
		}
		testing.Set(true)
		go func() {
			err := a.client.TestModel(context.Background(), kind, draft)
			if stopped.Load() {
				return
			}
			c.Post(func() {
				testing.Set(false)
				if err != nil {
					showToast(c, "测试失败", err.Error(), true)
					return
				}
				showToast(c, "连通性测试通过", "模型可以正常连接并返回结果。", false)
			})
		}()
	}

	saveModel := func() {
		d := settingsSig.Peek()
		if d == nil || saving.Peek() || testing.Peek() {
			return
		}
		next := d.Answer
		draft := buildDraft()
		if kind == "caption" {
			next.Caption = draft
		} else {
			next.Answer = draft
		}
		saving.Set(true)
		go func() {
			err := a.client.UpdateAnswer(context.Background(), next)
			if stopped.Load() {
				return
			}
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showToast(c, "保存失败", err.Error(), true)
					return
				}
				showToast(c, "保存成功", title+"已更新。", false)
				previewCap.Set(nil)
				onSaved()
			})
		}()
	}

	serviceOptions := func() []string {
		d := settingsSig.Get()
		opts := []string{noneLabel}
		if d == nil {
			return opts
		}
		ids := make([]string, 0, len(d.Services))
		for id := range d.Services {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			opts = append(opts, serviceLabelFor(d, id))
		}
		return opts
	}

	ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(title).Style(styleCardTitle)
			ui.Text(description).Style(styleHintText)
		})

		fieldBlock("服务", "", func() {
			ui.Select(serviceLabel, serviceOptions).Label(title + "服务").OnChange(func() {
				serviceID.Set(parseServiceID(settingsSig.Peek(), serviceLabel.Peek()))
				clearPreview()
			}).Style(s.Width(s.Fill))
		})

		fieldBlock("模型", "", func() {
			ui.Autocomplete(modelName, candidates, ui.AutocompleteOptions{OpenOnClick: true}).
				Label(title + "模型").
				Placeholder("deepseek-v4-flash").
				OnChange(clearPreview).
				Style(s.Width(s.Fill), styleMono)
			ui.Show(func() bool { return len(candidates.Get()) > 0 }, func() {
				ui.Text(func() string {
					return fmt.Sprintf("已列出 %d 个候选模型，也可以直接填写模型名称。", len(candidates.Get()))
				}).Style(styleHintText)
			})
		})

		// 能力识别区域
		ui.Column().Style(
			styleSectionCard,
			s.Width(s.Fill),
			s.Gap(10),
			ui.Animate(trPanel),
			s.Enter(s.Opacity(0), s.Y(-6)),
			s.Exit(s.Opacity(0), s.Y(-4)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("能力识别").Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Button("检查能力").Disabled(func() bool {
					return serviceID.Get() == "" || strings.TrimSpace(modelName.Get()) == ""
				}).OnClick(checkCap)
			})
			ui.Text(func() string {
				var shown Capability
				if p := previewCap.Get(); p != nil {
					shown = *p
				} else if d := settingsSig.Get(); d != nil {
					shown = d.Capability[kind]
				}
				if !shown.Matched {
					return "未匹配到模型库条目，请手动标注能力。"
				}
				visionStr := "不支持"
				if shown.Vision {
					visionStr = "支持"
				}
				toolStr := "不支持"
				if shown.ToolCall {
					toolStr = "支持"
				}
				ctxStr := ""
				if shown.Context > 0 {
					ctxStr = fmt.Sprintf(" · 上下文 %dK", (shown.Context+500)/1000)
				}
				return fmt.Sprintf("来源：%s · 图片 %s · 工具调用 %s%s", shown.Entry, visionStr, toolStr, ctxStr)
			}).Style(styleHintText)

			capCols := func() s.TrackList {
				if a.contentWidth(c) >= 460 {
					return s.Repeat(2, s.Fr(1))
				}
				return s.Repeat(1, s.Fr(1))
			}
			ui.Box().Style(s.Width(s.Fill), s.Columns(capCols), s.Gap(12)).Children(func() {
				fieldBlock("图片能力", "", func() {
					ui.Select(visionLabel, capOptions).Label(title + "图片能力").OnChange(clearPreview).Style(s.Width(s.Fill))
				})
				fieldBlock("工具调用", "", func() {
					ui.Select(toolCallLabel, capOptions).Label(title + "工具调用").OnChange(clearPreview).Style(s.Width(s.Fill))
				})
			})
		})

		// DeepSeek 专属推理强度
		ui.Show(func() bool {
			d := settingsSig.Get()
			if d == nil {
				return false
			}
			return d.Services[serviceID.Get()].Vendor == "deepseek"
		}, func() {
			fieldBlock("推理强度", "", func() {
				ui.Select(reasoningEffort, []string{"high", "max"}).Label(title + "推理强度").Style(s.Width(s.Fill))
			})
		})

		// 底部按钮行
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button(func() string {
					if testing.Get() {
						return "测试中..."
					}
					return "测试连通性"
				}).Disabled(func() bool {
					return testing.Get() || saving.Get() || strings.TrimSpace(modelName.Get()) == ""
				}).OnClick(runTest)
				if optional {
					ui.Button("清除").Disabled(saving).OnClick(func() {
						serviceID.Set("")
						serviceLabel.Set(noneLabel)
						modelName.Set("")
						visionLabel.Set("自动识别")
						toolCallLabel.Set("自动识别")
						clearPreview()
					})
				}
			})
			ui.PrimaryButton(func() string {
				if saving.Get() {
					return "保存中..."
				}
				return "保存"
			}).Disabled(func() bool {
				return saving.Get() || testing.Get()
			}).OnClick(saveModel)
		})
	})
}

func (a *App) renderCatalogCard(c *ui.Context, settingsSig *ui.Signal[*SettingsData], onSaved func()) {
	updating := ui.NewSignal(false)

	ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("模型库").Style(styleCardTitle)
			ui.Text("模型能力数据来自 models.dev，用于识别模型的图片与工具调用能力。").Style(styleHintText)
		})

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("数据来源").Style(styleHintText)
				ui.Dynamic(func() {
					origin := "内置数据"
					if d := settingsSig.Get(); d != nil && d.Catalog.Origin == "cache" {
						origin = "已在线更新"
					}
					pillBadge(origin, colorSubtle, s.Palette.Text)
				})
			})
			ui.Text(func() string {
				d := settingsSig.Get()
				if d == nil {
					return ""
				}
				return fmt.Sprintf("覆盖范围：%d 个厂商 · %d 个模型", d.Catalog.Vendors, d.Catalog.Entries)
			}).Style(s.FontSize(13))
			ui.Show(func() bool {
				d := settingsSig.Get()
				return d != nil && d.Catalog.Checked != ""
			}, func() {
				ui.Text(func() string {
					d := settingsSig.Get()
					if d == nil {
						return ""
					}
					return "上次检查：" + formatTimestamp(d.Catalog.Checked)
				}).Style(styleHintText)
			})
		})

		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(func() string {
				if updating.Get() {
					return "更新中..."
				}
				return "更新模型库"
			}).Disabled(updating).OnClick(func() {
				updating.Set(true)
				go func() {
					res, err := a.client.UpdateModels(context.Background())
					c.Post(func() {
						updating.Set(false)
						if err != nil {
							showToast(c, "更新失败", err.Error(), true)
							return
						}
						if res.Changed {
							showToast(c, "模型库已更新", "新的模型能力数据已生效。", false)
						} else {
							showToast(c, "模型库已是最新", "无需更新。", false)
						}
						onSaved()
					})
				}()
			})
		})
	})
}

func (a *App) renderAnswerTab(c *ui.Context, settingsSig *ui.Signal[*SettingsData], onSaved func()) {
	d := settingsSig.Peek()
	tempStr := ui.NewSignal(strconv.FormatFloat(d.Answer.Temperature, 'f', -1, 64))
	retriesStr := ui.NewSignal(strconv.Itoa(d.Answer.MaxRetries))
	agentEnabled := ui.NewSignal(d.Answer.Agent.Enabled)
	maxIter := d.Answer.Agent.MaxIterations
	if maxIter < 1 {
		maxIter = 3
	}
	agentStepsStr := ui.NewSignal(strconv.Itoa(maxIter))
	saving := ui.NewSignal(false)

	saveAnswer := func() {
		cur := settingsSig.Peek()
		if cur == nil || saving.Peek() {
			return
		}
		tempVal, err := strconv.ParseFloat(strings.TrimSpace(tempStr.Peek()), 64)
		if err != nil || tempVal < 0 || tempVal > 2 {
			showToast(c, "参数无效", "温度必须在 0 到 2 之间。", true)
			return
		}
		retriesVal, err := strconv.Atoi(strings.TrimSpace(retriesStr.Peek()))
		if err != nil || retriesVal < 0 || retriesVal > 5 {
			showToast(c, "参数无效", "异常重试次数必须在 0 到 5 之间。", true)
			return
		}
		stepsVal, err := strconv.Atoi(strings.TrimSpace(agentStepsStr.Peek()))
		if err != nil || stepsVal < 1 || stepsVal > 10 {
			showToast(c, "参数无效", "Agent 最大步数必须在 1 到 10 之间。", true)
			return
		}
		next := cur.Answer
		next.Temperature = tempVal
		next.MaxRetries = retriesVal
		next.Agent.Enabled = agentEnabled.Peek()
		next.Agent.MaxIterations = stepsVal

		saving.Set(true)
		go func() {
			err := a.client.UpdateAnswer(context.Background(), next)
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showToast(c, "保存失败", err.Error(), true)
					return
				}
				showToast(c, "保存成功", "答题设置已更新。", false)
				onSaved()
			})
		}()
	}

	ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("答题设置").Style(styleCardTitle)
			ui.Text("调整生成参数、异常重试与 Agent 模式。").Style(styleHintText)
		})

		fieldBlock("温度", "取值范围 0 到 2，数值越低输出越稳定。", func() {
			ui.TextInput(tempStr).Label("温度").Style(s.Width(s.Fill))
		})

		fieldBlock("异常重试次数", "模型调用失败或答案不符合题型要求时的最大重试次数（0 到 5，0 表示不重试）。", func() {
			ui.TextInput(retriesStr).Label("异常重试次数").Style(s.Width(s.Fill))
		})

		ui.Column().Style(styleSectionCard, s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Checkbox(agentEnabled, "启用 Agent 模式")
			ui.Text("让模型分步推理并调用历史题目检索工具，需要回答模型支持工具调用。").Style(styleHintText)
		})

		ui.Show(agentEnabled, func() {
			fieldBlock("最大步数", "Agent 分步推理上限（1 到 10）。", func() {
				ui.TextInput(agentStepsStr).Label("最大步数").Style(s.Width(s.Fill))
			})
		})

		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Text("图片处理方式由回答模型的能力自动决定").Style(styleHintText)
			ui.PrimaryButton(func() string {
				if saving.Get() {
					return "保存中..."
				}
				return "保存配置"
			}).Disabled(saving).OnClick(saveAnswer)
		})
	})
}

func (a *App) renderServerTab(c *ui.Context) {
	info := a.info.Peek()
	initHost := info.Host
	if initHost == "" {
		initHost = "127.0.0.1"
	}
	initPort := info.Port
	if initPort <= 0 {
		initPort = 8000
	}

	hostSig := ui.NewSignal(initHost)
	portSig := ui.NewSignal(strconv.Itoa(initPort))
	saving := ui.NewSignal(false)

	saveServer := func() {
		if saving.Peek() {
			return
		}
		host := strings.TrimSpace(hostSig.Peek())
		if host == "" {
			showToast(c, "参数无效", "请填写监听主机地址。", true)
			return
		}
		port, err := strconv.Atoi(strings.TrimSpace(portSig.Peek()))
		if err != nil || port < 1 || port > 65535 {
			showToast(c, "参数无效", "端口必须在 1 到 65535 之间。", true)
			return
		}
		saving.Set(true)
		go func() {
			err := a.client.UpdateServer(context.Background(), host, port)
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showToast(c, "保存失败", err.Error(), true)
					return
				}
				a.triggerRefreshInfo()
				showToast(c, "保存成功", "监听配置已保存，重启应用后生效。", false)
			})
		}()
	}

	ui.Column().Style(styleCard, s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("服务设置").Style(styleCardTitle)
			ui.Text("配置本地 HTTP 题库服务的监听地址与端口，修改后需重启应用生效。").Style(styleHintText)
		})

		ui.Column().Style(styleSectionCard, s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(func() string {
				addr := a.info.Get().Address
				if addr == "" {
					addr = "127.0.0.1:8000"
				}
				return "当前监听地址：http://" + addr
			}).Style(styleMono, s.FontSize(13))
			ui.Text(func() string {
				v := a.info.Get().Version
				if v == "" {
					v = "dev"
				}
				return "当前版本：" + v
			}).Style(styleHintText)
		})

		fieldBlock("监听主机", "本机使用建议填写 127.0.0.1；局域网或服务器部署可填写 0.0.0.0。", func() {
			ui.TextInput(hostSig).Label("监听主机").Placeholder("127.0.0.1").Style(s.Width(s.Fill), styleMono)
		})

		fieldBlock("监听端口", "端口号范围 1 到 65535，默认 8000。", func() {
			ui.TextInput(portSig).Label("监听端口").Placeholder("8000").Style(s.Width(s.Fill), styleMono)
		})

		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Text("修改端口后请记得在 OCS 脚本中重新复制题库配置。").Style(styleHintText)
			ui.PrimaryButton(func() string {
				if saving.Get() {
					return "保存中..."
				}
				return "保存服务设置"
			}).Disabled(saving).OnClick(saveServer)
		})
	})
}
