package ui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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

// rowPal donne les couleurs d'une ligne selon son état : normale, sélectionnée (fond
// cyan, texte sombre) ou sélection atténuée (focus ailleurs).
type rowPal struct {
	text, dim, bright, sky, tag, mark color.Color
	bg                                color.Color // nil : pas de fond
	sel                               bool        // sélection cyan : pastilles et statuts en sombre
}

func palette(sel, soft bool) rowPal {
	switch {
	case sel && !soft:
		return rowPal{text: colOnSel, dim: colOnSelDim, bright: colOnSel, sky: colOnSel, tag: colOnSelTag, mark: colOnSel, bg: colAccent, sel: true}
	case sel && soft:
		return rowPal{text: colText, dim: colDim, bright: colBright, sky: colSky, tag: colPurple, mark: colYellow, bg: colSoft}
	}
	return rowPal{text: colText, dim: colDim, bright: colBright, sky: colSky, tag: colPurple, mark: colYellow}
}

// status renvoie la couleur d'un statut (pastille, latence) dans cette palette.
func (p rowPal) status(c color.Color) color.Color {
	if p.sel {
		return colOnSel
	}
	return c
}

// line termine une ligne : fond éventuel et largeur exacte.
func (p rowPal) line(s string, w int) string {
	if p.bg != nil {
		return fillBG(s, w, p.bg)
	}
	return padTo(s, w)
}

// marked surligne la première occurrence de q (en minuscules) dans txt.
func (p rowPal) marked(txt, q string, base color.Color, bold bool) string {
	st := fg(base).Bold(bold)
	i := -1
	if q != "" {
		i = strings.Index(strings.ToLower(txt), q)
	}
	if i < 0 {
		return st.Render(txt)
	}
	mark := fg(p.mark).Bold(true)
	if p.sel {
		mark = mark.Underline(true)
	}
	return st.Render(txt[:i]) + mark.Render(txt[i:i+len(q)]) + st.Render(txt[i+len(q):])
}
