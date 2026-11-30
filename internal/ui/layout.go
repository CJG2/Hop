package ui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"charm.land/lipgloss/v2"
)

// Mise en page (hauteurs) : en-tête 1 · recherche 3 · panneaux · barre de touches 1.
// Les panneaux ont un cadre (2 lignes) : la liste affiche m.h-7 lignes.
const chromeRows = 1 + 3 + 1 + 2

// Marge latérale, comme le padding du prototype.
const margin = 1

func (m *Model) listHeight() int { return max(1, m.h-chromeRows) }

func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "hop"
	if !m.deps.InTmux {
		v.BackgroundColor = colBg // dans tmux, c'est la configuration qui pose le fond
	}
	return v
}

func (m *Model) render() string {
	if m.w < 60 || m.h < 12 {
		return stDim.Render("hop : agrandis le terminal (60×12 minimum)")
	}
	W := m.w - 2*margin
	var rows []string
	rows = append(rows, m.header(W))
	rows = append(rows, m.searchRow(W)...)
	leftW := m.leftWidth()
	rightW := W - leftW - 1
	left := m.panel(m.listLines(leftW-4), leftW, m.listBorder())
	right := m.panel(m.detailLines(rightW-4, m.h-7), rightW, colBorder)
	for i := range left {
		rows = append(rows, left[i]+" "+right[i])
	}
	rows = append(rows, m.keybar(W))
	pad := strings.Repeat(" ", margin)
	for i := range rows {
		rows[i] = pad + padTo(rows[i], W) + pad
	}
	base := strings.Join(rows, "\n")

	layers := []*lipgloss.Layer{lipgloss.NewLayer(base)}
	if over, x, y := m.overlay(); over != "" {
		layers = append(layers, lipgloss.NewLayer(over).X(x).Y(y).Z(1))
	}
	if m.toast != "" {
		t := m.toastBox()
		layers = append(layers, lipgloss.NewLayer(t).X(m.w-margin-lipgloss.Width(t)-1).Y(m.h-1-lipgloss.Height(t)).Z(2))
	}
	if len(layers) == 1 {
		return base
	}
	return lipgloss.NewCompositor(layers...).Render()
}

// panel encadre des lignes (largeur extérieure w) sur toute la hauteur des panneaux.
func (m *Model) panel(lines []string, w int, border color.Color) []string {
	return box(lines, w-4, m.h-7, border, nil)
}

func (m *Model) listBorder() color.Color {
	if m.pane == paneCtr {
		return colBorder
	}
	return colListBorder
}

// leftWidth : l'arbre prend la place dont il a besoin, entre 40 % et 52 % (proportions
// du prototype : 1,08 pour la liste, 1 pour le détail).
func (m *Model) leftWidth() int {
	longest := 0
	for _, h := range m.inv.Hosts() {
		longest = max(longest, lipgloss.Width(h.Alias))
	}
	W := m.w - 2*margin
	need := 4 + 4 + longest + 2 + m.addrWidth() + 2 + 12 + 13
	return min(max(need, W*40/100), W*52/100)
}
