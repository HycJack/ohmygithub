package main

import "github.com/nsgo-dev/nsgo/core"

// workbench is the app's look, "Ink & Run": slate ink for the page and
// cards, and one run-green accent that marks what is live — an open pull
// request, a passing check, the button that starts something. Numbers,
// repository slugs and refs are set in the system's fixed-pitch font, so a
// column of them lines up as a terminal's does. It follows ui's parts: a
// page, flat cards over it, a well inside a card, and one accent.
func workbench() *core.Theme {
	t := core.DefaultTheme()
	t.Radius = 10

	ink := core.RGB(0x0f1720)
	light := core.Palette{
		Background:     core.RGB(0xf7f9fa),
		Surface:        core.RGB(0xffffff),
		SurfaceHover:   ink.Faded(0.05),
		SurfacePressed: ink.Faded(0.09),
		Border:         ink.Faded(0.12),
		Text:           ink,
		TextMuted:      ink.Faded(0.55),
		Accent:         core.RGB(0x0b7a53),
		AccentHover:    core.RGB(0x096947),
		AccentPressed:  core.RGB(0x07573c),
		AccentText:     core.RGB(0xffffff),
		Danger:         core.RGB(0xc02b2b),
		Warning:        core.RGB(0x9a6207),
		Success:        core.RGB(0x0b7a53),
		Selection:      core.RGBA(0x0b9e6c, 0.18),
		Focus:          core.RGBA(0x0b9e6c, 0.55),
		Scrollbar:      ink.Faded(0.26),
		Colors: map[string]core.Color{
			"inset":       core.RGB(0xf1f4f6),
			"raised":      core.RGB(0xffffff),
			"field":       core.RGB(0xfbfcfd),
			"fieldBorder": core.RGB(0x0f1720).Faded(0.16),
			"line":        core.RGB(0x0f1720).Faded(0.08),
			"faint":       core.RGB(0x0f1720).Faded(0.38),
			"accentFill":  core.RGB(0x0b8a5d),
			"light":       core.RGB(0x101a24),
			"onLight":     core.RGB(0xfbfdfd),
			"track":       core.RGB(0x0f1720).Faded(0.22),
			"knob":        core.RGB(0xffffff),
			"code":        core.RGB(0x1d2b36),
			"info":        core.RGB(0x1f6fd0),
			"down":        core.RGB(0xc02b2b),
		},
	}

	chalk := core.RGB(0xe6eef4)
	dark := core.Palette{
		Background:     core.RGB(0x0a0f14),
		Surface:        core.RGB(0x111820),
		SurfaceHover:   chalk.Faded(0.07),
		SurfacePressed: chalk.Faded(0.12),
		Border:         chalk.Faded(0.14),
		Text:           chalk,
		TextMuted:      chalk.Faded(0.55),
		Accent:         core.RGB(0x3ddc97),
		AccentHover:    core.RGB(0x5ce5aa),
		AccentPressed:  core.RGB(0x2fc585),
		AccentText:     core.RGB(0x04140d),
		Danger:         core.RGB(0xff7b72),
		Warning:        core.RGB(0xe3b341),
		Success:        core.RGB(0x3ddc97),
		Selection:      core.RGBA(0x3ddc97, 0.24),
		Focus:          core.RGBA(0x3ddc97, 0.75),
		Scrollbar:      chalk.Faded(0.28),
		Colors: map[string]core.Color{
			"inset":       core.RGB(0x0d131a),
			"raised":      core.RGB(0x18212b),
			"field":       core.RGB(0x0c1219),
			"fieldBorder": core.RGB(0xe6eef4).Faded(0.16),
			"line":        core.RGB(0xe6eef4).Faded(0.09),
			"faint":       core.RGB(0xe6eef4).Faded(0.38),
			"accentFill":  core.RGB(0x22c98c),
			"light":       core.RGB(0xe6eef4),
			"onLight":     core.RGB(0x0a0f14),
			"track":       core.RGB(0xe6eef4).Faded(0.26),
			"knob":        core.RGB(0xf2f7fb),
			"code":        core.RGB(0xc7d6e2),
			"info":        core.RGB(0x6cb2ff),
			"down":        core.RGB(0xff7b72),
		},
	}
	t.Light, t.Dark = light, dark
	return t
}

// applyAppearance shows the app in the appearance the settings choose, or
// the system's.
func applyAppearance(t *core.Theme, mode string, cx *core.Scope) {
	cx.SetTheme(t)
	switch mode {
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	default:
		cx.SetAppearance(core.AppearanceSystem)
	}
}
