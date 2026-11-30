package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/state"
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

// ---------- en-tête, recherche, barre de touches ----------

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
			keys = append(keys, [2]string{"Ctrl+←→", "onglets"}, [2]string{"Ctrl+G", "session"})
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

// ---------- arbre ----------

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

// fit tronque un texte brut à w colonnes.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func (m *Model) lastSeen(h *inventory.Host) string {
	t, _ := m.st.Seen(h.Alias)
	return state.Ago(t, m.deps.Now())
}

// ---------- détail ----------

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

// ---------- conteneurs (panneau de droite) ----------

// ctrSection rend l'en-tête « Conteneurs Docker (n) », la boîte des conteneurs et la
// fiche du conteneur sélectionné, sur room lignes au plus.
func (m *Model) ctrSection(host *inventory.Host, w, room int) []string {
	k := strings.ToLower(host.Alias)
	snap := m.snapshot(host)
	focus := m.pane == paneCtr

	n := "?"
	if snap != nil && snap.Unavailable == "" {
		n = strconv.Itoa(len(snap.Containers))
	}
	key := chip("→ entrer")
	if focus {
		key = lipgloss.NewStyle().Foreground(colOnSel).Background(colAccent).Render(" ← sortir ")
	}
	sub, subCol := "non listé · r", colDim
	switch {
	case m.fetching[k]:
		sub, subCol = "◌ docker ps…", colYellow
	case m.fetchErr[k] != "":
		sub, subCol = "docker ps impossible", colRed
	case snap != nil && snap.Unavailable != "":
		sub = "indisponible"
	case snap != nil:
		sub = "docker ps · " + state.Ago(snap.At, m.deps.Now()) + " · r"
	}
	// Si la place manque : d'abord la forme courte de l'état, puis sans la pastille
	// « → entrer » (l'action reste rappelée en bas du panneau).
	title := stDim.Render("▾ ") + stText.Bold(true).Render("Conteneurs Docker ("+n+")")
	fits := func(t, s string) bool { return lipgloss.Width(t)+2+lipgloss.Width(s) <= w }
	if !fits(title+" "+key, sub) {
		sub = strings.TrimPrefix(sub, "docker ps · ")
	}
	if fits(title+" "+key, sub) {
		title += " " + key
	}
	head := spread(title, fg(subCol).Render(sub), w)

	border := colBorder
	if focus {
		border = colAccent
	}
	sel, passive := -1, -1
	if focus {
		sel = m.ctrIdx
	} else if r, ok := m.cur(); ok && r.kind == rowCtr {
		for i, c := range m.containers(host) {
			if c.ID == r.k.ID {
				passive = i
			}
		}
	}
	var card []string
	if all, hi := m.containers(host), max(sel, passive); hi >= 0 && hi < len(all) {
		card = ctrCard(all[hi], w)
	}
	boxH := room - 1 - 2 - len(card)
	if boxH < 3 && len(card) > 0 { // pas la place pour la fiche
		card, boxH = nil, room-3
	}
	if boxH < 1 {
		return []string{head}
	}

	var body []string
	if snap == nil || len(snap.Containers) == 0 {
		// La raison, sans le nom de l'hôte (déjà affiché), repliée sur plusieurs lignes.
		why := strings.TrimPrefix(m.noCtrReason(host), host.Alias+" : ")
		why = strings.ToUpper(why[:1]) + why[1:]
		body = strings.Split(stDim.Width(w-4).Render(why), "\n")
	} else {
		body = ctrBody(snap.Groups(), w-4, sel, passive, boxH)
	}
	return append(append([]string{head}, box(body, w-4, boxH, border, colBoxBg)...), card...)
}

// ctrBody rend les groupes (service ECS) et leurs conteneurs, en faisant défiler pour
// garder la sélection visible.
func ctrBody(groups []docker.Group, w, sel, passive, h int) []string {
	nameW := 0
	for _, c := range docker.Flatten(groups) {
		nameW = max(nameW, lipgloss.Width(ctrName(c)))
	}
	var body []string
	target, idx := 0, 0
	for _, g := range groups {
		label := stSky.Bold(true).Render(g.Service)
		if g.Standalone {
			label = stSky.Bold(true).Render("hors ECS")
		}
		if g.Env != "" {
			label += " " + stTag.Render("#"+g.Env)
		}
		var meta string
		switch {
		case g.System:
			meta = "agent ECS"
		case g.Rev == "":
			meta = g.Tag
		default:
			meta = strings.TrimPrefix(g.Tag+" · rév. "+g.Rev, " · ")
		}
		body = append(body, spread(label, stDim.Render(meta), w))
		for _, c := range g.Items {
			if idx == sel || idx == passive {
				target = len(body)
			}
			body = append(body, ctrLine(c, w, nameW, idx == sel, idx == passive))
			idx++
		}
	}
	start := 0
	if target >= h {
		start = target - h + 1
	}
	return body[start:min(len(body), start+h)]
}

func ctrName(k docker.Container) string {
	if k.Standalone {
		return k.Names
	}
	return k.Part
}

// ctrLine : pastille, nom, premier port (+n), ancienneté — comme le prototype.
func ctrLine(k docker.Container, w, maxName int, active, passive bool) string {
	p := palette(active || passive, passive && !active)
	dot := colGreen
	switch {
	case !k.Running(), k.Health() == "unhealthy":
		dot = colRed
	case k.Health() == "starting":
		dot = colYellow
	}
	ports := strings.Split(k.PortsShort(), ", ")
	port := "—"
	if ports[0] != "" {
		port = ports[0]
		if len(ports) > 1 {
			port += " +" + strconv.Itoa(len(ports)-1)
		}
	}
	upW, portW := 8, 16
	nameW := min(maxName+2, max(8, w-4-upW-portW))
	line := fg(p.status(dot)).Render("  ▣ ") +
		padTo(fg(p.text).Render(fit(ctrName(k), nameW-1)), nameW) +
		padTo(fg(p.dim).Render(fit(port, portW-1)), portW)
	return p.line(spread(line, fg(p.dim).Render(k.Uptime()), w), w)
}

// ctrCard : la fiche du conteneur sélectionné (Image, ID, Ports, Cmd).
func ctrCard(k docker.Container, w int) []string {
	status := fg(colGreen).Render(k.Status)
	if !k.Running() || k.Health() == "unhealthy" {
		status = fg(colRed).Render(k.Status)
	}
	ports := strings.ReplaceAll(k.PortsShort(), ", ", " · ")
	if ports == "" {
		ports = "aucun port publié"
	}
	cmd := strings.Trim(k.Command, `"`)
	if cmd == "" {
		cmd = "—"
	}
	lbl := func(s string) string { return stDim.Render(fmt.Sprintf("%-7s", s)) }
	image := k.Image
	if lipgloss.Width(image) > w-4-7 { // registre trop long : nom court de l'image
		image = image[strings.LastIndex(image, "/")+1:]
	}
	lines := []string{
		lbl("Image") + stBright.Render(image),
		lbl("ID") + stText.Render(k.ShortID()+" · ") + status,
		lbl("Ports") + stText.Render(ports),
		lbl("Cmd") + fg(colMint).Render(cmd),
	}
	return box(lines, w-4, len(lines), colBorder, nil)
}

// ---------- utilitaires ----------

func plural(n int, one, many string) string {
	if n > 1 {
		return strconv.Itoa(n) + " " + many
	}
	return strconv.Itoa(n) + " " + one
}

func (m *Model) tilde(p string) string {
	if m.deps.Home != "" && strings.HasPrefix(p, m.deps.Home+"/") {
		return "~" + p[len(m.deps.Home):]
	}
	return p
}
