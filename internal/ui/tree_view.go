package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/state"
)

func (m *Model) listLines(w int) []string {
	if len(m.rows) == 0 {
		return []string{"", stDim.Render("Rien ne correspond. ") + chip("Esc") + stDim.Render(" effacer · ") +
			chip("a") + stDim.Render(" ajouter un hôte · ") + chip("c") + stDim.Render(" créer un cluster")}
	}
	q := strings.ToLower(strings.TrimSpace(m.query))
	end := min(len(m.rows), m.offset+m.listHeight())
	lines := make([]string, 0, end-m.offset)
	for i := m.offset; i < end; i++ {
		sel := i == m.sel
		lines = append(lines, m.rowLine(m.rows[i], palette(sel, sel && m.pane == paneCtr), q, w))
	}
	return lines
}

func (m *Model) rowLine(r row, p rowPal, q string, w int) string {
	switch r.kind {
	case rowCluster:
		caret := "▾"
		if !m.forcedOpen() && m.collapsed(r.c) {
			caret = "▸"
		}
		nameCol := p.sky
		if r.c.Solo {
			nameCol = p.text
		}
		left := fg(p.dim).Render(caret+" ") + p.marked(r.c.Name, q, nameCol, true) +
			fg(p.dim).Render(" · "+plural(len(r.c.Hosts), "hôte", "hôtes"))
		for _, t := range r.c.Tags {
			left += fg(p.tag).Render("  #" + t)
		}
		txt, col := m.reachSum(r.c.Hosts)
		return p.line(spread(left, fg(p.status(col)).Render(txt), w), w)

	case rowCtr:
		k := r.k
		left := fg(p.dim).Render("    ↳ ") + fg(p.status(colSky)).Render("▣ ") + p.marked(k.Label(), q, p.text, false)
		right := fg(p.dim).Render(k.Tag+"  ") + fg(p.status(colGreen)).Render("↑ "+k.Uptime()) + fg(p.dim).Render("  conteneur")
		return p.line(spread(left, right, w), w)
	}

	h := r.h
	ipW, stW, lastW := m.addrWidth()+2, 12, 13
	if w-4-ipW-stW-lastW < 11 {
		lastW = 0
	}
	nameW := max(8, w-4-ipW-stW-lastW)
	hq := ""
	if r.direct {
		hq = q
	}
	ch, col, txt := statusMark(m.status(h))
	line := fg(p.status(col)).Render("  "+ch+" ") +
		padTo(p.marked(fit(h.Alias, nameW-1), hq, p.text, false), nameW) +
		padTo(p.marked(fit(h.Addr(), ipW-1), hq, p.dim, false), ipW) +
		padTo(fg(p.status(col)).Render(fit(txt, stW-1)), stW)
	if lastW > 0 {
		line += fg(p.dim).Render(fit(m.lastSeen(h), lastW))
	}
	return p.line(line, w)
}

// addrWidth : largeur de la plus longue adresse (colonne IP de la liste).
func (m *Model) addrWidth() int {
	w := 7
	for _, h := range m.inv.Hosts() {
		w = max(w, lipgloss.Width(h.Addr()))
	}
	return min(w, 24)
}

func (m *Model) lastSeen(h *inventory.Host) string {
	t, _ := m.st.Seen(h.Alias)
	return state.Ago(t, m.deps.Now())
}
