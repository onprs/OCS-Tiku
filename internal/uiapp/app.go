package uiapp

import (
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
	}
}

// Navigate 切换到指定页面路径（"/"、"/records"、"/settings"）。
func (a *App) Navigate(path string) {
	if a.router != nil && a.router.Path() != path {
		a.router.Push(path)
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
				a.renderTopNav()
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.MinHeight(0),
			).Children(func() {
				// 宽屏左侧导航栏
				ui.Show(func() bool { return !compact.Get() }, func() {
					a.renderSidebar()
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
		})
	}
}

func (a *App) renderSidebar() {
	ui.Column().Style(
		s.Width(216),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(colorCard),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
		s.Padding(20, 12),
		s.Gap(18),
	).Children(func() {
		ui.Column().Style(s.Padding(0, 8), s.Gap(2)).Children(func() {
			ui.Text("OCS 题库").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			ui.Text("本地大模型答题服务").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})

		ui.Divider()

		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			for _, item := range navItems {
				it := item
				isActive := func() bool {
					cur := a.router.Path()
					if it.path == "/" {
						return cur == "/" || cur == ""
					}
					return cur == it.path
				}
				ui.Button(it.title).Style(
					s.Width(s.Fill),
					s.Justify(s.Start),
					s.Padding(9, 12),
					s.Radius(8),
					s.FontSize(14),
					s.Background(func() s.Color {
						if isActive() {
							return colorAccentSoft
						}
						return s.Transparent
					}),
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
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).OnClick(func() {
					a.Navigate(it.path)
				})
			}
		})
	})
}

func (a *App) renderTopNav() {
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
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, item := range navItems {
				it := item
				isActive := func() bool {
					cur := a.router.Path()
					if it.path == "/" {
						return cur == "/" || cur == ""
					}
					return cur == it.path
				}
				ui.Button(it.title).Style(
					s.Padding(6, 10),
					s.Radius(6),
					s.FontSize(13),
					s.Background(func() s.Color {
						if isActive() {
							return colorAccentSoft
						}
						return s.Transparent
					}),
					s.TextColor(func() s.Color {
						if isActive() {
							return colorAccentText
						}
						return s.Palette.Text
					}),
					s.BorderWidth(0),
				).OnClick(func() {
					a.Navigate(it.path)
				})
			}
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
