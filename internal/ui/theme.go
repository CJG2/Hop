package ui

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
)

// Fonds du prototype.
var (
	colBg          = lipgloss.Color("#121316") // fond du terminal
	colBoxBg       = lipgloss.Color("#0c0d10") // boîtes (conteneurs, nœuds, champs, aperçu)
	colModalBg     = lipgloss.Color("#181a1f") // fenêtres
	colSoft        = lipgloss.Color("#1f2937") // sélection atténuée, pastille active, message
	colToastBorder = lipgloss.Color("#374151")
	colListBorder  = lipgloss.Color("#3a3f48") // liste quand elle a le focus
	colOnSelDim    = lipgloss.Color("#0b2530") // texte secondaire sur la sélection cyan
	colOnSelTag    = lipgloss.Color("#2e1065")
	colMint        = lipgloss.Color("#a7f3d0")
	colOnDanger    = lipgloss.Color("#1a0606")
)

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// bgSeq renvoie la séquence ANSI qui pose le fond c.
func bgSeq(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
}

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
