package ui

import (
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

func (m *Model) header(w int) string {
	n, nc := len(m.inv.Hosts()), m.inv.RealClusters()
	sum := plural(n, "hôte", "hôtes") + " · " + plural(nc, "cluster", "clusters")
	if ctrs, known := m.ctrCount(m.inv.Hosts()); known {
		sum += " · " + plural(ctrs, "conteneur", "conteneurs")
	}
	if up, down := m.counts(); up+down > 0 {
		sum += " · " + strconv.Itoa(up) + "/" + strconv.Itoa(n) + " joignables"
	}
	return spread(stAccent.Render("◆ hop")+"  "+stDim.Render(sum), stDim.Render("? aide"), w)
}

// searchRow : la recherche encadrée, puis les filtres Tab en pastilles encadrées.
func (m *Model) searchRow(w int) []string {
	up, down := m.counts()
	pills := []struct {
		label string
		n     int
	}{{"Tous", len(m.inv.Hosts())}, {"Joignables", up}, {"Injoignables", down}}
	var pillBoxes [][]string
	pillsW := 0
	for i, p := range pills {
		txt := p.label + " " + strconv.Itoa(p.n)
		border, body := colBorder, stDim.Render(txt)
		var bg color.Color
		if scope(i) == m.scope {
			border, body, bg = colAccent, fg(colBright).Render(txt), colSoft
		}
		pillBoxes = append(pillBoxes, box([]string{body}, lipgloss.Width(txt), 1, border, bg))
		pillsW += lipgloss.Width(txt) + 4 + 1
	}

	searchW := w - pillsW - 4 // intérieur de la boîte de recherche
	border := colBorder
	if m.searching {
		border = colAccent
	}
	content := stAccent.Render("/") + "  "
	switch {
	case m.query != "":
		content += stBright.Render(m.query)
	case !m.searching:
		content += stDim.Render("chercher : hôte, cluster, IP, conteneur, image docker…")
	}
	if m.searching {
		content += lipgloss.NewStyle().Background(colKeyChip).Render(" ")
	}
	hint := "appuie sur /"
	if m.searching {
		hint = "↑↓ ⏎ · Esc sortir"
	}
	if q := strings.TrimSpace(m.query); q != "" {
		n := 0
		for _, r := range m.rows {
			if r.kind != rowCluster {
				n++
			}
		}
		hint = plural(n, "résultat", "résultats") + " · " + hint
	}
	search := box([]string{spread(content, stDim.Render(hint), searchW)}, searchW, 1, border, nil)

	out := make([]string, 3)
	for i := range out {
		out[i] = search[i]
		for _, p := range pillBoxes {
			out[i] += " " + p[i]
		}
	}
	return out
}

// keybar : les raccourcis du moment, en pastilles (comme la barre du prototype).
func (m *Model) keybar(w int) string {
	var keys [][2]string
	switch {
	case m.form != nil || m.help:
		keys = [][2]string{{"Esc", "fermer"}}
	case m.searching:
		keys = [][2]string{{"↑↓", "choisir"}, {"⏎", "ouvrir"}, {"Esc", "effacer, puis sortir"}, {"Ctrl+U", "tout effacer"}}
	case m.pane == paneCtr:
		keys = [][2]string{{"↑↓", "conteneur"}, {"⏎", "shell"}, {"l", "logs"}, {"y", "copier docker exec"}, {"r", "docker ps"}, {"←", "retour"}, {"?", "aide"}}
	default:
		keys = [][2]string{{"↑↓", "naviguer"}, {"→", "conteneurs"}, {"⏎", "connecter"}, {"/", "chercher"}, {"p", "ping"}, {"P", "tout pinger"},
			{"a", "hôte"}, {"c", "cluster"}, {"e", "éditer"}, {"d", "supprimer"}, {"?", "aide"}}
		if m.deps.Sessions != nil {
			keys = append(keys, [2]string{"Maj+←→", "onglets"}, [2]string{"Ctrl+G", "session"})
		}
	}
	if l := chips(keys, w); len(l) > 0 {
		return l[0]
	}
	return ""
}

func (m *Model) toastBox() string {
	w := min(lipgloss.Width(m.toast), m.w-12, 90)
	return strings.Join(box([]string{fg(colBright).Render(fit(m.toast, w))}, w, 1, colToastBorder, colSoft), "\n")
}
