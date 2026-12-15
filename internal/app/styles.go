package app

import (
	s "github.com/egoist/mygo/style"
)

var (
	// Canvas & surface hierarchy (Light: soft gray canvas + crisp white cards; Dark: deep canvas + elevated cards)
	canvasBg      = s.LightDark(s.Hex("#f9fafc"), s.Hex("#15171d"))
	sidebarBg     = s.LightDark(s.Hex("#f0f3f8"), s.Hex("#1b1e26"))
	cardBg        = s.LightDark(s.Hex("#ffffff"), s.Hex("#20242e"))
	cardSubtleBg  = s.LightDark(s.Hex("#f5f7fa"), s.Hex("#292e3a"))
	cardBorderCol = s.LightDark(s.RGBA(15, 23, 42, 0.10), s.RGBA(255, 255, 255, 0.08))
	hairlineCol   = s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.10))
	cardShadowCol = s.LightDark(s.RGBA(15, 23, 42, 0.025), s.RGBA(0, 0, 0, 0.0))

	// Adaptive semantic tint colors (used strictly for icon tiles, key metrics, and status pills)
	successBg = s.LightDark(s.Hex("#ddf6ec"), s.Hex("#14532d"))
	successFg = s.LightDark(s.Hex("#087954"), s.Hex("#86efac"))
	warnBg    = s.LightDark(s.Hex("#fef3c7"), s.Hex("#451a03"))
	warnFg    = s.LightDark(s.Hex("#b45309"), s.Hex("#fcd34d"))
	dangerBg  = s.LightDark(s.Hex("#fee2e2"), s.Hex("#450a0a"))
	dangerFg  = s.LightDark(s.Hex("#b91c1c"), s.Hex("#fca5a5"))
	accentBg  = s.LightDark(s.Hex("#e3edff"), s.Hex("#172554"))
	accentFg  = s.LightDark(s.Hex("#215fc6"), s.Hex("#93c5fd"))
	purpleBg  = s.LightDark(s.Hex("#ede9fe"), s.Hex("#2e1065"))
	purpleFg  = s.LightDark(s.Hex("#6d28d9"), s.Hex("#c4b5fd"))
	cyanBg    = s.LightDark(s.Hex("#cffafe"), s.Hex("#083344"))
	cyanFg    = s.LightDark(s.Hex("#0e7490"), s.Hex("#67e8f9"))

	// Layout containers
	rootRow = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(canvasBg),
	)

	sidebarCol = s.Of(
		s.Width(212), s.NoShrink(true),
		s.Height(s.Fill),
		s.Background(sidebarBg),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(hairlineCol),
	)

	mainCol = s.Of(
		s.Grow(1),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(canvasBg),
	)

	topBar = s.Of(
		s.Width(s.Fill),
		s.Padding(21, 24, 16, 24),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(14),
		s.Background(canvasBg),
	)

	statusBar = s.Of(
		s.Width(s.Fill),
		s.Height(30),
		s.Padding(0, 20),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(hairlineCol),
		s.Background(cardBg),
	)

	// Floating white / elevated cards
	cardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(12),
		s.Radius(11),
		s.Background(cardBg),
		s.BorderWidth(1),
		s.BorderColor(cardBorderCol),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 6, Color: cardShadowCol}),
	)

	subRowStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 12),
		s.Radius(10),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Background(cardSubtleBg),
	)

	listItemStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(10),
		s.Gap(4),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	listItemSelected = s.Of(
		s.Background(s.Palette.Selection),
		s.Hover(s.Background(s.Palette.Selection)),
	)

	// Sidebar nav item styles
	navRowStyle = s.Of(
		s.Height(39),
		s.Width(s.Fill),
		s.Padding(10, 11),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)

	barButton      = s.Of(compactBtn, s.Height(32), s.Gap(6), s.Background(cardBg), s.BorderColor(cardBorderCol))
	barIcon        = s.Of(s.Width(16), s.Height(16))
	toolbar        = s.Of(s.Width(s.Fill), s.Padding(0, 24, 14, 24), s.Gap(12), s.Align(s.Center), s.Justify(s.SpaceBetween))
	navRowSelected = s.Of(
		s.Background(accentBg),
		s.Hover(s.Background(accentBg)),
		s.TextColor(accentFg),
	)

	// Typography hierarchy

	titleText = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)

	cardTitle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)

	sectionHeading = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
	)

	mutedText = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)

	monoText = s.Of(
		s.Font("Menlo, SF Mono, ui-monospace, monospace"),
		s.FontSize(12),
	)

	// Pills / tags
	pillBase = s.Of(
		s.Padding(3, 7),
		s.Radius(6),
		s.FontSize(11),
		s.FontWeight(s.Medium),
	)

	pillSuccess = s.Of(pillBase, s.Background(successBg), s.TextColor(successFg))
	pillWarn    = s.Of(pillBase, s.Background(warnBg), s.TextColor(warnFg))
	pillDanger  = s.Of(pillBase, s.Background(dangerBg), s.TextColor(dangerFg))
	pillAccent  = s.Of(pillBase, s.Background(accentBg), s.TextColor(accentFg))
	pillPurple  = s.Of(pillBase, s.Background(purpleBg), s.TextColor(purpleFg))
	pillCyan    = s.Of(pillBase, s.Background(cyanBg), s.TextColor(cyanFg))
	pillMuted   = s.Of(pillBase, s.Background(cardSubtleBg), s.TextColor(s.Palette.TextMuted))

	compactBtn = s.Of(
		s.Padding(6, 11),
		s.Radius(8),
		s.FontSize(12),
	)

	dangerBtn = s.Of(
		compactBtn,
		s.TextColor(s.Palette.Danger),
	)
)
