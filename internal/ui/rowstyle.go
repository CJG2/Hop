package ui

import (
	"image/color"
	"strings"
)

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
