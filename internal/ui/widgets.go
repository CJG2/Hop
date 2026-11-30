package ui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// fillBG pose le fond bg sur toute la ligne, y compris après chaque remise à zéro des
// styles internes, et complète jusqu'à w colonnes.
func fillBG(s string, w int, bg color.Color) string {
	seq := bgSeq(bg)
	s = ansi.Truncate(s, w, "…")
	s = strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+seq)
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+seq)
	if n := w - ansi.StringWidth(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return seq + s + "\x1b[m"
}

// padTo complète (ou tronque) une ligne à w colonnes, sans fond.
func padTo(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	if n := w - ansi.StringWidth(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return s
}

// spread place left et right aux deux bords d'une ligne de w colonnes. Si tout ne tient
// pas, right est tronqué (puis abandonné s'il ne reste presque plus de place).
func spread(left, right string, w int) string {
	lw := ansi.StringWidth(left)
	if room := w - lw - 2; ansi.StringWidth(right) > room {
		if room < 8 {
			return padTo(left, w)
		}
		right = ansi.Truncate(right, room, "…")
	}
	return left + strings.Repeat(" ", w-lw-ansi.StringWidth(right)) + right
}

// box dessine un cadre arrondi autour de lignes (largeur intérieure w, hauteur h),
// avec une marge d'une colonne de chaque côté ; bg non nil remplit l'intérieur.
func box(lines []string, w, h int, border, bg color.Color) []string {
	b := fg(border)
	out := []string{b.Render("╭" + strings.Repeat("─", w+2) + "╮")}
	for i := 0; i < h; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		if bg != nil {
			l = fillBG(" "+padTo(l, w)+" ", w+2, bg)
		} else {
			l = " " + padTo(l, w) + " "
		}
		out = append(out, b.Render("│")+l+b.Render("│"))
	}
	return append(out, b.Render("╰"+strings.Repeat("─", w+2)+"╯"))
}

// chip affiche une touche comme dans le prototype : fond gris, texte clair.
func chip(k string) string {
	return lipgloss.NewStyle().Foreground(colKeyChip).Background(colBorder).Render(" " + k + " ")
}

// chips aligne des paires (touche, libellé) sur des lignes de w colonnes au plus.
func chips(items [][2]string, w int) []string {
	var lines []string
	cur := ""
	for _, it := range items {
		part := chip(it[0]) + " " + stDim.Render(it[1])
		switch {
		case cur == "":
			cur = part
		case ansi.StringWidth(cur)+2+ansi.StringWidth(part) <= w:
			cur += "  " + part
		default:
			lines = append(lines, cur)
			cur = part
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
