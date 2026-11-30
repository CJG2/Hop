package ui

import (
	"charm.land/lipgloss/v2"
)

// Palette du prototype : thème sombre, accent cyan.
var (
	colAccent  = lipgloss.Color("#2bb3d9")
	colSky     = lipgloss.Color("#7dd3fc")
	colText    = lipgloss.Color("#d6d8dc")
	colBright  = lipgloss.Color("#f3f4f6")
	colDim     = lipgloss.Color("#8b919c")
	colBorder  = lipgloss.Color("#2c2f36")
	colOnSel   = lipgloss.Color("#071318") // texte sur la ligne sélectionnée (fond cyan)
	colGreen   = lipgloss.Color("#4ade80")
	colRed     = lipgloss.Color("#f87171")
	colYellow  = lipgloss.Color("#facc15")
	colPurple  = lipgloss.Color("#d8b4fe")
	colKeyChip = lipgloss.Color("#e5e7eb")
)

var (
	stText   = lipgloss.NewStyle().Foreground(colText)
	stBright = lipgloss.NewStyle().Foreground(colBright)
	stDim    = lipgloss.NewStyle().Foreground(colDim)
	stAccent = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stSky    = lipgloss.NewStyle().Foreground(colSky)
	stTag    = lipgloss.NewStyle().Foreground(colPurple)
	stKey    = lipgloss.NewStyle().Foreground(colKeyChip)
	stMark   = lipgloss.NewStyle().Foreground(colYellow).Bold(true)
	stErr    = lipgloss.NewStyle().Foreground(colRed)

	stPanel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(0, 1)
)
