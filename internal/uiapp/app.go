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
	router.Transition = ui.PageNone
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
}

var navItems = []navItem{
	{title: "数据看板", path: "/"},
	{title: "题库记录", path: "/records"},
	{title: "系统设置", path: "/settings"},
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
				ctx.SetTheme(ui.LightTheme())
			case 2:
				ctx.SetTheme(ui.DarkTheme())
			default:
				ctx.SetTheme(nil)
			}
		}

		compact := ui.NewMemo(func() bool {
			return ctx.Size().Get().Width < 820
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
		).Children(func() {
			// 窄屏顶部导航栏
			ui.Show(compact, func() {
				a.renderTopNav(applyTheme)
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
			).Children(func() {
				// 宽屏左侧导航栏
				ui.Show(func() bool { return !compact.Get() }, func() {
					a.renderSidebar(applyTheme)
				})

				// 主内容区
				ui.Box().Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Height(s.Fill),
					s.Overflow(s.Scroll),
				).Children(func() {
					a.router.View(func(r *ui.Route) {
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
					}).Style(s.Width(s.Fill))
				})
			})

			// 全局模拟测试答题弹窗
			a.renderTestQuestionDialog(ctx)
		})
	}
}

func (a *App) renderNavButton(item navItem, fullWidth bool) {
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

	if !fullWidth {
		ui.Button(item.title).Style(
			s.Padding(6, 10),
			s.Radius(6),
			s.FontSize(13),
			s.Background(navBg),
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
			s.BorderWidth(0),
		).OnHover(func(in bool) {
			hovered.Set(in)
		}).OnClick(func() {
			a.Navigate(item.path)
		})
		return
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(9, 12),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Background(navBg),
	).Role(ui.RoleButton).Label(item.title).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		a.Navigate(item.path)
	}).Children(func() {
		ui.Box().Style(
			s.Width(3),
			s.Height(16),
			s.Radius(2),
			s.Background(func() s.Color {
				if isActive() {
					return s.Palette.Accent
				}
				return s.Transparent
			}),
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
		)
	})
}

func (a *App) renderSidebar(applyTheme func()) {
	ui.Column().Style(
		s.Width(224),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(colorCard),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.Padding(20, 12),
		s.Gap(16),
	).Children(func() {
		ui.Column().Style(s.Padding(0, 8), s.Gap(2)).Children(func() {
			ui.Text("OCS 题库").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			ui.Text("大模型题库服务").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})

		ui.Divider()

		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			for _, item := range navItems {
				a.renderNavButton(item, true)
			}
		})

		// 弹性空白把底部状态栏推至底部
		ui.Box().Style(s.Grow(1))

		// 底部运行状态与主题切换
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(colorSubtle),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(10),
				s.Padding(10, 12),
				s.Gap(6),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.Success))
						ui.Text("服务运行中").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					})
					ui.Text(func() string {
						v := a.info.Get().Version
						if v == "" {
							return ""
						}
						return v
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

func (a *App) renderTopNav(applyTheme func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(colorCard),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.Padding(10, 14),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Wrap(true),
	).Children(func() {
		ui.Text("OCS 题库").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			for _, item := range navItems {
				a.renderNavButton(item, false)
			}
			ui.Button(func() string {
				switch a.themeMode.Get() {
				case 1:
					return "浅色"
				case 2:
					return "深色"
				default:
					return "自动"
				}
			}).Style(s.Padding(5, 8), s.FontSize(12)).OnClick(func() {
				a.themeMode.Set((a.themeMode.Peek() + 1) % 3)
				applyTheme()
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
