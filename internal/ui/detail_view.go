package ui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/CJG2/Hop/internal/inventory"
)

func (m *Model) detailLines(w, h int) []string {
	r, ok := m.cur()
	if !ok {
		return []string{stDim.Render("Aucune sélection.")}
	}
	if r.kind == rowCluster {
		return m.clusterDetail(r.c, w, h)
	}
	return m.hostDetail(r.h, w, h)
}

// stack place top en haut, bottom tout en bas, et donne le milieu à fill(hauteur).
func stack(top []string, fill func(int) []string, bottom []string, h int) []string {
	mid := fill(max(0, h-len(top)-len(bottom)-1))
	out := append(append([]string{}, top...), mid...)
	for len(out) < h-len(bottom) {
		out = append(out, "")
	}
	return append(out, bottom...)
}

func (m *Model) hostDetail(h *inventory.Host, w, height int) []string {
	parent := h.Cluster.Name
	if h.Cluster.Solo {
		parent = inventory.SoloName
	}
	ch, col, txt := statusMark(m.status(h))
	switch s := m.status(h); s.state {
	case pingUnknown:
		txt = "pas encore pingé · p"
	case pingDown:
		txt = "injoignable · " + s.reason
	case pingUp:
		txt = "joignable · " + txt
	}
	conn := h.User + "@" + h.Addr() + ":" + h.PortOrDefault()
	if h.IdentityFile != "" {
		conn += " · " + h.IdentityFile[strings.LastIndex(h.IdentityFile, "/")+1:]
	}
	conn += " · vu " + m.lastSeen(h)
	if len(h.Tags) > 0 {
		conn += " · #" + strings.Join(h.Tags, " #")
	}
	top := []string{
		stDim.Render(parent + " ›"),
		stBright.Bold(true).Render(h.Alias) + "  " + fg(col).Render(ch+" "+txt),
		stDim.Render(fit(conn, w)),
		"",
	}

	var acts [][2]string
	if m.pane == paneCtr {
		acts = [][2]string{{"⏎", "shell (docker exec)"}, {"l", "logs"}, {"y", "copier"}, {"←", "retour"}}
	} else {
		acts = [][2]string{{"⏎", "connecter"}, {"→", "conteneurs"}, {"r", "docker ps"}, {"p", "ping"}, {"e", "éditer"}, {"d", "supprimer"}}
	}
	return stack(top, func(room int) []string { return m.ctrSection(h, w, room) }, chips(acts, w), height)
}

func (m *Model) clusterDetail(c *inventory.Cluster, w, height int) []string {
	title := "cluster"
	if c.Solo {
		title = "groupe automatique"
	}
	reach, rcol := m.reachSum(c.Hosts)
	tag := "sans tag"
	if len(c.Tags) > 0 {
		tag = "#" + strings.Join(c.Tags, " #")
	}
	sub := tag + " · " + hostRange(c.Hosts)
	if n, known := m.ctrCount(c.Hosts); known {
		sub += " · " + plural(n, "conteneur", "conteneurs")
	}
	top := []string{
		stDim.Render(title),
		stSky.Bold(true).Render(c.Name) + "  " + fg(rcol).Render(reach),
		stDim.Render(fit(sub, w)),
		"",
	}
	nodes := func(room int) []string {
		head := spread(stDim.Render("▾ ")+stText.Bold(true).Render("Nœuds ("+strconv.Itoa(len(c.Hosts))+")"), fg(rcol).Render(reach), w)
		inner := max(1, room-3)
		nameW := 0
		for _, h := range c.Hosts {
			nameW = max(nameW, lipgloss.Width(h.Alias))
		}
		var items []string
		for _, h := range c.Hosts {
			ch, col, _ := statusMark(m.status(h))
			left := fg(col).Render(" "+ch+" ") + stText.Render(padTo(h.Alias, nameW+3)) + stDim.Render(h.Addr())
			items = append(items, spread(left, stDim.Render(m.ctrSummary(h)), w-4))
		}
		if len(items) > inner {
			items = items[:inner]
		}
		return append([]string{head}, box(items, w-4, min(inner, max(1, len(items))), colBorder, colBoxBg)...)
	}
	var acts [][2]string
	if c.Solo {
		acts = [][2]string{{"⏎", "plier"}, {"p", "pinger ces hôtes"}, {"r", "docker ps partout"}, {"a", "ajouter un hôte"}}
	} else {
		acts = [][2]string{{"⏎", "plier"}, {"p", "pinger le cluster"}, {"r", "docker ps partout"}, {"a", "ajouter un nœud"}, {"e", "renommer"}, {"d", "supprimer"}}
	}
	return stack(top, nodes, chips(acts, w), height)
}

// hostRange résume les adresses d'un groupe : « 10.200.0.193 → 10.200.0.196 ».
func hostRange(hosts []*inventory.Host) string {
	switch len(hosts) {
	case 0:
		return "vide"
	case 1:
		return hosts[0].Addr()
	}
	return hosts[0].Addr() + " → " + hosts[len(hosts)-1].Addr()
}

// ctrSummary résume les conteneurs d'un nœud pour le détail du cluster.
func (m *Model) ctrSummary(h *inventory.Host) string {
	k := strings.ToLower(h.Alias)
	switch s := m.snapshot(h); {
	case m.fetching[k]:
		return "docker ps…"
	case m.fetchErr[k] != "":
		return "docker ps ✗"
	case s == nil:
		return "—"
	case s.Unavailable != "":
		return "pas de docker"
	default:
		return strconv.Itoa(len(s.Containers)) + " ctr"
	}
}
