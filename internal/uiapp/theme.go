package uiapp

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appLightTheme 与 appDarkTheme 基于 MyGo 默认中性主题，清除 InactiveAccent，
// 避免浏览器首屏未点击画布或窗口失焦时主按钮、品牌图标与折线图整体变灰。
func appLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.InactiveAccent = s.Color{}
	return t
}

func appDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.InactiveAccent = s.Color{}
	return t
}

// 严格对齐 MyGo 原生中性灰（Zinc）色温体系，避免与系统窗口及原生控件产生冷暖色温割裂。
var (
	colorSidebar     = s.LightDark(s.Hex("#f4f4f5"), s.Hex("#141417"))
	colorCanvas      = s.LightDark(s.Hex("#fafafa"), s.Hex("#18181b"))
	colorCard        = s.LightDark(s.Hex("#ffffff"), s.Hex("#202024"))
	colorSubtle      = s.LightDark(s.Hex("#f4f4f5"), s.Hex("#27272b"))
	colorBorder      = s.LightDark(s.Hex("#e4e4e7"), s.Hex("#2e2e33"))
	colorBorderHover = s.LightDark(s.Hex("#d4d4d8"), s.Hex("#3f3f46"))
	colorCodeBg      = s.LightDark(s.Hex("#f4f4f5"), s.Hex("#111114"))
	colorCodeFg      = s.LightDark(s.Hex("#18181b"), s.Hex("#e4e4e7"))

	// 柔和低饱和语义色，保证深色/浅色下都克制平衡、不刺眼。
	colorAccentSoft  = s.LightDark(s.RGBA(37, 99, 235, 0.10), s.RGBA(59, 130, 246, 0.18))
	colorAccentText  = s.LightDark(s.Hex("#2563eb"), s.Hex("#60a5fa"))
	colorSuccessSoft = s.LightDark(s.RGBA(22, 163, 74, 0.11), s.RGBA(34, 197, 94, 0.16))
	colorSuccessText = s.LightDark(s.Hex("#15803d"), s.Hex("#4ade80"))
	colorWarnSoft    = s.LightDark(s.RGBA(217, 119, 6, 0.10), s.RGBA(245, 158, 11, 0.14))
	colorWarnText    = s.LightDark(s.Hex("#b45309"), s.Hex("#fbbf24"))
	colorDangerSoft  = s.LightDark(s.RGBA(220, 38, 38, 0.10), s.RGBA(239, 68, 68, 0.16))
	colorDangerText  = s.LightDark(s.Hex("#b91c1c"), s.Hex("#f87171"))

	// GPU 驱动的交互过渡动画定义
	trHover = &ui.Transition{
		Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
	}
	trSnappy = &ui.Transition{
		Animation: ui.Snappy,
	}
	trPanel = &ui.Transition{
		Animation:    ui.Smooth,
		Height:       true,
		Opacity:      true,
		ExitDuration: 130 * time.Millisecond,
	}
	trDialog = &ui.Transition{
		Animation:    ui.Snappy,
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     ui.EaseIn,
	}

	shadowCardHover = s.LightDark(s.RGBA(0, 0, 0, 0.07), s.RGBA(0, 0, 0, 0.32))
	shadowDialog    = s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.55))

	styleCard = s.Of(
		s.Background(colorCard),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Radius(11),
		s.Padding(16, 18),
		s.Gap(12),
	)

	styleInteractiveCard = s.Of(
		styleCard,
		s.Hover(
			s.BorderColor(colorBorderHover),
			s.Y(-2),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: shadowCardHover}),
		),
		ui.Animate(trSnappy),
	)

	styleSectionCard = s.Of(
		s.Background(colorSubtle),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Radius(9),
		s.Padding(12, 14),
		s.Gap(8),
	)

	styleDialogPanel = s.Of(
		s.Background(colorCard),
		s.Radius(14),
		s.BorderWidth(1),
		s.BorderColor(colorBorderHover),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Color: shadowDialog}),
		s.Padding(20),
		s.Gap(12),
		ui.Animate(trDialog),
		s.Enter(s.Opacity(0), s.Scale(0.96), s.Y(8)),
		s.Exit(s.Opacity(0), s.Scale(0.97), s.Y(6)),
	)

	stylePageTitle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)

	stylePageSubtitle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)

	styleCardTitle = s.Of(
		s.FontSize(15),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)

	styleFieldLabel = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
	)

	styleHintText = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)

	styleMono = s.Of(
		s.Font("monospace"),
		s.FontSize(12),
	)
)

func pillBadge(text string, bg, fg s.Color) ui.Element {
	return ui.Row().Style(
		s.Background(bg),
		s.Radius(999),
		s.Padding(2, 8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.MaxWidth(s.Fill),
		s.MinWidth(0),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg), s.SingleLine(true))
	})
}

func iconActionButton(icon *ui.SVG, label string, primary bool, onClick func()) ui.Element {
	bg := s.Palette.Surface
	bgHover := s.Palette.SurfaceHover
	bgPress := s.Palette.SurfacePressed
	fg := s.Palette.Text
	borderW := float32(1)
	if primary {
		bg = s.Palette.Accent
		bgHover = s.Palette.AccentHover
		bgPress = s.Palette.AccentPressed
		fg = s.Palette.AccentText
		borderW = 0
	}
	return ui.Row().Style(
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Padding(7, 12),
		s.Radius(7),
		s.Background(bg),
		s.BorderWidth(borderW),
		s.BorderColor(colorBorder),
		s.TextColor(fg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(bgHover)),
		s.Pressed(s.Background(bgPress), s.Scale(0.97)),
		ui.Animate(trHover),
	).Role(ui.RoleButton).Label(label).OnClick(onClick).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(fg))
		}
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true))
	})
}

func fieldBlock(label, hint string, control func()) {
	ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(styleFieldLabel)
		control()
		if hint != "" {
			ui.Text(hint).Style(styleHintText)
		}
	})
}

func showToast(c *ui.Context, title, desc string, isError bool) {
	if c == nil {
		return
	}
	kind := "success"
	if isError {
		kind = "error"
	}
	c.AddToast(ui.Toast{
		Title:       title,
		Description: desc,
		Type:        kind,
	})
}
