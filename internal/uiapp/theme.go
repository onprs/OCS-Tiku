package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	colorCanvas = s.LightDark(s.Hex("#f8fafc"), s.Hex("#0b1120"))
	colorCard   = s.LightDark(s.Hex("#ffffff"), s.Hex("#111827"))
	colorSubtle = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#1e293b"))
	colorCodeBg = s.LightDark(s.Hex("#0f172a"), s.Hex("#020617"))
	colorCodeFg = s.Hex("#e2e8f0")

	colorAccentSoft  = s.LightDark(s.Hex("#dbeafe"), s.Hex("#1e3a8a"))
	colorAccentText  = s.LightDark(s.Hex("#1d4ed8"), s.Hex("#93c5fd"))
	colorSuccessSoft = s.LightDark(s.Hex("#dcfce7"), s.Hex("#14532d"))
	colorSuccessText = s.LightDark(s.Hex("#15803d"), s.Hex("#86efac"))
	colorWarnSoft    = s.LightDark(s.Hex("#fef3c7"), s.Hex("#78350f"))
	colorWarnText    = s.LightDark(s.Hex("#b45309"), s.Hex("#fcd34d"))
	colorDangerSoft  = s.LightDark(s.Hex("#fee2e2"), s.Hex("#7f1d1d"))
	colorDangerText  = s.LightDark(s.Hex("#b91c1c"), s.Hex("#fca5a5"))

	styleCard = s.Of(
		s.Background(colorCard),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(12),
		s.Padding(18),
		s.Gap(12),
	)

	styleSectionCard = s.Of(
		s.Background(colorSubtle),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(10),
		s.Padding(12),
		s.Gap(8),
	)

	stylePageTitle = s.Of(
		s.FontSize(24),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)

	stylePageSubtitle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)

	styleCardTitle = s.Of(
		s.FontSize(16),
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
	return ui.Box().Style(
		s.Background(bg),
		s.Radius(999),
		s.Padding(2, 8),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true))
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
