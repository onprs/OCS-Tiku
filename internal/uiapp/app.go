package uiapp

import (
	"context"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Options 配置管理界面的运行选项。
type Options struct {
	Client          Client
	InitialPath     string
	HistoryMode     ui.HistoryMode
	DisablePolling  bool
	RefreshInterval time.Duration
	OnTitle         func(string)
}

// App 管理整个纯 Go 界面的共享依赖与路由状态。
type App struct {
	client          Client
	router          *ui.Router
	disablePolling  bool
	refreshInterval time.Duration
	onTitle         func(string)

	info           *ui.Signal[AppInfo]
	infoLoaded     *ui.Signal[bool]
	themeMode      *ui.Signal[int] // 0: 跟随系统, 1: 浅色, 2: 深色
	testDialogOpen *ui.Signal[bool]
	recordsVersion *ui.Signal[int]
	refreshInfoFn  func()
}

type navIndicatorMatch struct{}

var navIndicatorTr = &ui.Transition{
	Animation: ui.Snappy,
	Match:     navIndicatorMatch{},
}

// New 创建 OCS 题库管理界面实例。
func New(opts Options) *App {
	initial := opts.InitialPath
	if initial == "" {
		initial = "/"
	}
	interval := opts.RefreshInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	router := ui.NewRouter(initial)
	router.HistoryMode = opts.HistoryMode
	router.Transition = ui.PageFade
	pageAnim := ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	router.Animation = &pageAnim
	return &App{
		client:          opts.Client,
		router:          router,
		disablePolling:  opts.DisablePolling,
		refreshInterval: interval,
		onTitle:         opts.OnTitle,
		info:            ui.NewSignal(AppInfo{}),
		infoLoaded:      ui.NewSignal(false),
		themeMode:       ui.NewSignal(0),
		testDialogOpen:  ui.NewSignal(false),
		recordsVersion:  ui.NewSignal(0),
	}
}

// Navigate 切换到指定页面路径（"/"、"/records"、"/settings"）。
func (a *App) Navigate(path string) {
	if a.router != nil && a.router.Path() != path {
		a.router.Push(path)
	}
}

func (a *App) triggerRefreshInfo() {
	if a.refreshInfoFn != nil {
		a.refreshInfoFn()
	}
}

type navItem struct {
	title string
	path  string
	icon  *ui.SVG
}

var navItems = []navItem{
	{title: "数据看板", path: "/", icon: iconDashboard},
	{title: "题库记录", path: "/records", icon: iconRecords},
	{title: "系统设置", path: "/settings", icon: iconSettings},
}

const (
	sidebarWidth      float32 = 226
	compactBreakpoint float32 = 820
	topNavTwoRowWidth float32 = 540
	pageMaxWidth      float32 = 1180
)

func (a *App) contentWidth(c *ui.Context) float32 {
	w := c.Size().Get().Width
	if w >= compactBreakpoint {
		return w - sidebarWidth
	}
	return w
}

func (a *App) pagePadding(c *ui.Context) s.Attr {
	return s.Of(
		s.PaddingTop(func() float32 {
			if c.Size().Get().Width < compactBreakpoint {
				return 16
			}
			if c.TitleBar().Get().Height > 0 {
				return 16
			}
			return 28
		}),
		s.PaddingBottom(func() float32 {
			if c.Size().Get().Width < compactBreakpoint {
				return 24
			}
			return 32
		}),
		s.PaddingX(func() float32 {
			if c.Size().Get().Width < compactBreakpoint {
				return 16
			}
			return 28
		}),
	)
}

// View 返回可直接挂载到 mygo.WindowOptions.Content 或 ui.NewTester 的根视图函数。
func (a *App) View() func() {
	return func() {
		ctx := ui.Current()
		stopped := &atomic.Bool{}
		ui.OnCleanup(func() { stopped.Store(true) })

		refreshInfo := func() {
			go func() {
				info, err := a.client.GetInfo(context.Background())
				if err != nil || stopped.Load() {
					return
				}
				ctx.Post(func() {
					if stopped.Load() {
						return
					}
					a.info.Set(info)
					a.infoLoaded.Set(true)
				})
			}()
		}
		a.refreshInfoFn = refreshInfo
		refreshInfo()

		applyTheme := func() {
			switch a.themeMode.Peek() {
			case 1:
				ctx.SetTheme(appLightTheme())
			case 2:
				ctx.SetTheme(appDarkTheme())
			default:
				ctx.SetThemes(appLightTheme(), appDarkTheme())
			}
		}
		applyTheme()

		compact := ui.NewMemo(func() bool {
			return ctx.Size().Get().Width < compactBreakpoint
		})
		if a.onTitle != nil {
			ui.Effect(func() {
				if title := a.router.Title(); title != "" {
					a.onTitle(title)
				}
			})
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(colorCanvas),
		).
			OnShortcut(ui.Cmd, ui.Key1, func() { a.Navigate("/") }).
			OnShortcut(ui.Cmd, ui.Key2, func() { a.Navigate("/records") }).
			OnShortcut(ui.Cmd, ui.Key3, func() { a.Navigate("/settings") }).
			Children(func() {
				// 窄屏顶部一体化导航栏
				ui.Show(compact, func() {
					a.renderTopNav(ctx, applyTheme)
				})

				ui.Row().Style(
					s.Width(s.Fill),
					s.Grow(1),
					s.MinHeight(0),
				).Children(func() {
					// 宽屏左侧原生导航栏（顶天立地与标题栏融为一体）
					ui.Show(func() bool { return !compact.Get() }, func() {
						a.renderSidebar(ctx, applyTheme)
					})

					// 右侧主区域：顶部一体化融合拖拽标题条 + 可滚动页面内容
					ui.Column().Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(s.Fill),
					).Children(func() {
						// 宽屏且桌面隐藏标题栏时，在顶部保留与系统控制按钮对齐的融合拖拽区
						ui.Show(func() bool {
							return !compact.Get() && ctx.TitleBar().Get().Height > 0
						}, func() {
							a.renderWindowTitleStrip(ctx)
						})

						a.router.View(func(r *ui.Route) {
							// 每个页面拥有独立垂直滚动容器与水平居中画布，避免宽屏内容偏左及切页串用滚动偏移
							r.Page().Style(
								s.Width(s.Fill),
								s.Overflow(s.Scroll),
								s.Align(s.Center),
							)
							switch {
							case r.Match("/records"):
								r.Title("题库记录 - OCS 题库")
								a.renderRecordsPage()
							case r.Match("/settings"):
								r.Title("系统设置 - OCS 题库")
								a.renderSettingsPage()
							default:
								r.Title("数据看板 - OCS 题库")
								a.renderDashboardPage()
							}
						}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
					})
				})

				// 全局模拟测试答题弹窗
				a.renderTestQuestionDialog(ctx)
			})
	}
}

func (a *App) renderWindowTitleStrip(ctx *ui.Context) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(func() s.Length {
			h := ctx.TitleBar().Get().Height
			if h < 36 {
				h = 36
			}
			return s.Length(h)
		}),
		s.PaddingLeft(24),
		s.PaddingRight(func() float32 {
			r := ctx.TitleBar().Get().Right
			if r < 16 {
				return 16
			}
			return r + 8
		}),
		s.Align(s.Center),
		s.Justify(s.End),
		s.Background(colorCanvas),
	).DragWindow().Children(func() {
		ui.Text(func() string {
			addr := a.info.Get().Address
			if addr == "" {
				return ""
			}
			return "http://" + addr
		}).Style(styleMono, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *App) renderCompactNavButton(item navItem, grow bool) {
	hovered := ui.NewSignal(false)
	isActive := func() bool {
		cur := a.router.Path()
		if item.path == "/" {
			return cur == "/" || cur == ""
		}
		return cur == item.path
	}
	navBg := func() s.Color {
		if isActive() {
			return colorAccentSoft
		}
		if hovered.Get() {
			return s.Palette.SurfaceHover
		}
		return s.Transparent
	}

	el := ui.Row().Style(
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(5),
		s.Padding(6, 10),
		s.Radius(7),
		s.Cursor(s.CursorPointer),
		s.Background(navBg),
		s.Pressed(s.Scale(0.97)),
		ui.Animate(trHover),
	)
	if grow {
		el.Style(s.Grow(1), s.MinWidth(0))
	}
	el.Role(ui.RoleButton).Label(item.title).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		a.Navigate(item.path)
	}).Children(func() {
		ui.Icon(item.icon).Style(
			s.Width(14),
			s.Height(14),
			s.Shrink(0),
			s.TextColor(func() s.Color {
				if isActive() {
					return colorAccentText
				}
				return s.Palette.TextMuted
			}),
		)
		ui.Text(item.title).Style(
			s.FontSize(13),
			s.SingleLine(true),
			s.TextColor(func() s.Color {
				if isActive() {
					return colorAccentText
				}
				return s.Palette.Text
			}),
			s.FontWeight(func() s.Weight {
				if isActive() {
					return s.Semibold
				}
				return s.Regular
			}),
		)
	})
}

func (a *App) renderNavButton(item navItem, fullWidth bool) {
	if !fullWidth {
		a.renderCompactNavButton(item, false)
		return
	}
	hovered := ui.NewSignal(false)
	isActive := func() bool {
		cur := a.router.Path()
		if item.path == "/" {
			return cur == "/" || cur == ""
		}
		return cur == item.path
	}
	navBg := func() s.Color {
		if isActive() {
			return colorAccentSoft
		}
		if hovered.Get() {
			return s.Palette.SurfaceHover
		}
		return s.Transparent
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(9, 10),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Background(navBg),
		s.Pressed(s.Scale(0.985)),
		ui.Animate(trHover),
	).Role(ui.RoleButton).Label(item.title).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		a.Navigate(item.path)
	}).Children(func() {
		// 共享元素弹簧滑动指示条
		ui.Box().Style(s.Width(3), s.Height(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Show(isActive, func() {
				ui.Box().Style(
					s.Width(3),
					s.Height(16),
					s.Radius(2),
					s.Background(s.Palette.Accent),
					ui.Animate(navIndicatorTr),
				)
			})
		})
		ui.Icon(item.icon).Style(
			s.Width(16),
			s.Height(16),
			s.TextColor(func() s.Color {
				if isActive() {
					return colorAccentText
				}
				return s.Palette.TextMuted
			}),
			ui.Animate(trHover),
		)
		ui.Text(item.title).Style(
			s.FontSize(14),
			s.TextColor(func() s.Color {
				if isActive() {
					return colorAccentText
				}
				return s.Palette.Text
			}),
			s.FontWeight(func() s.Weight {
				if isActive() {
					return s.Semibold
				}
				return s.Regular
			}),
			ui.Animate(trHover),
		)
	})
}

func (a *App) renderSidebar(ctx *ui.Context, applyTheme func()) {
	ui.Column().Style(
		s.Width(sidebarWidth),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(colorSidebar),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(colorBorder),
		s.Padding(0, 12, 16, 12),
		s.Gap(12),
	).Children(func() {
		// 顶部品牌区兼作窗口拖拽句柄，自动为 macOS 交通灯留白
		ui.Column().Style(
			s.Width(s.Fill),
			s.PaddingTop(func() float32 {
				tb := ctx.TitleBar().Get()
				if tb.Left > 0 && tb.Height > 0 {
					return tb.Height + 6
				}
				if tb.Height > 0 {
					return 16
				}
				return 18
			}),
			s.PaddingBottom(6),
			s.PaddingX(6),
		).DragWindow().Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(
					s.Width(30),
					s.Height(30),
					s.Radius(8),
					s.Background(s.Palette.Accent),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Icon(iconBrand).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.AccentText))
				})
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("OCS 题库").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
					ui.Text("大模型题库服务").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		})

		ui.Divider()

		ui.Column().Style(s.Gap(3), s.Width(s.Fill)).Children(func() {
			for _, item := range navItems {
				a.renderNavButton(item, true)
			}
		})

		// 弹性留白兼支持拖拽窗口
		ui.Box().Style(s.Grow(1), s.Width(s.Fill)).DragWindow()

		// 底部运行状态与主题切换
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(colorCard),
				s.BorderWidth(1),
				s.BorderColor(colorBorder),
				s.Radius(10),
				s.Padding(10, 12),
				s.Gap(5),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.Success))
						ui.Text("服务运行中").Style(s.FontSize(12), s.FontWeight(s.Medium))
					})
					ui.Text(func() string {
						return a.info.Get().Version
					}).Style(styleMono, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(func() string {
					addr := a.info.Get().Address
					if addr == "" {
						return "127.0.0.1:8000"
					}
					return addr
				}).Style(styleMono, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Show(func() bool { return a.info.Get().AnswerModel != "" }, func() {
					ui.Text(func() string {
						return a.info.Get().AnswerModel
					}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})

			ui.Segmented(a.themeMode, "自动", "浅色", "深色").
				FillEqually().
				Label("界面外观").
				OnChange(applyTheme).
				Style(s.Width(s.Fill))
		})
	})
}

func (a *App) renderTopNav(ctx *ui.Context, applyTheme func()) {
	twoRow := ui.NewMemo(func() bool {
		return ctx.Size().Get().Width < topNavTwoRowWidth
	})

	renderBrand := func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
			ui.Box().Style(
				s.Width(24),
				s.Height(24),
				s.Radius(6),
				s.Background(s.Palette.Accent),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(iconBrand).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.AccentText))
			})
			ui.Text("OCS 题库").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.NoWrap(true))
		})
	}

	renderThemeToggle := func() {
		ui.Button(func() string {
			switch a.themeMode.Get() {
			case 1:
				return "浅色"
			case 2:
				return "深色"
			default:
				return "自动"
			}
		}).Style(s.Padding(5, 8), s.FontSize(12), s.Shrink(0)).OnClick(func() {
			a.themeMode.Set((a.themeMode.Peek() + 1) % 3)
			applyTheme()
		})
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(colorSidebar),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorBorder),
		s.PaddingTop(func() float32 {
			tb := ctx.TitleBar().Get()
			if tb.Height > 0 {
				return tb.Height + 6
			}
			return 10
		}),
		s.PaddingBottom(10),
		s.PaddingX(14),
		s.Gap(8),
	).DragWindow().Children(func() {
		ui.Show(twoRow, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				renderBrand()
				renderThemeToggle()
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				for _, item := range navItems {
					a.renderCompactNavButton(item, true)
				}
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				renderBrand()
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					for _, item := range navItems {
						a.renderCompactNavButton(item, false)
					}
					renderThemeToggle()
				})
			})
		})
	})
}

// scheduleRepeating 按固定间隔调用 fn，视图卸载时自动停止。
func scheduleRepeating(c *ui.Context, interval time.Duration, stopped *atomic.Bool, fn func()) func() {
	var cancel func()
	var arm func()
	arm = func() {
		if stopped.Load() {
			return
		}
		cancel = c.After(interval, func() {
			if stopped.Load() {
				return
			}
			fn()
			arm()
		})
	}
	arm()
	return func() {
		if cancel != nil {
			cancel()
		}
	}
}
