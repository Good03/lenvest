package tui

import "charm.land/lipgloss/v2"

type styles struct {
	title, section, selected, text, muted, warning, rising, falling lipgloss.Style
}

func newStyles(dark bool) styles {
	pick := lipgloss.LightDark(dark)
	accent := pick(lipgloss.Color("#60428A"), lipgloss.Color("#C4A9E9"))
	text := pick(lipgloss.Color("#30283A"), lipgloss.Color("#E6DFEC"))
	muted := pick(lipgloss.Color("#62586C"), lipgloss.Color("#B4A8BD"))
	surface := pick(lipgloss.Color("#EDE4F7"), lipgloss.Color("#392D4B"))
	warning := pick(lipgloss.Color("#85461F"), lipgloss.Color("#E8B280"))
	return styles{
		title:    lipgloss.NewStyle().Foreground(accent).Bold(true),
		section:  lipgloss.NewStyle().Foreground(accent).Bold(true),
		selected: lipgloss.NewStyle().Foreground(text).Background(surface).Bold(true),
		text:     lipgloss.NewStyle().Foreground(text),
		muted:    lipgloss.NewStyle().Foreground(muted),
		warning:  lipgloss.NewStyle().Foreground(warning),
		rising:   lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#24613E"), lipgloss.Color("#91D8AC"))),
		falling:  lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#963D48"), lipgloss.Color("#F0A6AA"))),
	}
}
