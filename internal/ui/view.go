package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/state"
)

// Hauteurs fixes : en-tête (1) + recherche (3) + pied (1) ; bordures des panneaux (2).
const chromeRows = 1 + 3 + 1 + 2

func (m *Model) listHeight() int { return max(1, m.h-chromeRows) }

func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "hop"
	return v
}

func (m *Model) render() string {
	if m.w < 60 || m.h < 12 {
		return stDim.Render("hop : agrandis le terminal (60×12 minimum)")
	}
	var body string
	if m.form != nil {
		body = lipgloss.Place(m.w, m.h-5, lipgloss.Center, lipgloss.Center, m.formBox())
	} else if m.help {
		body = lipgloss.Place(m.w, m.h-5, lipgloss.Center, lipgloss.Center, m.helpBox())
	} else {
		leftW := m.leftWidth()
		rightW := m.w - leftW - 1
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			m.panel(m.listLines(leftW-4), leftW),
			" ",
			m.panel(m.detailLines(rightW-4), rightW))
	}
	return strings.Join([]string{m.header(), m.searchBox(), body, m.footer()}, "\n")
}

// leftWidth : l'arbre prend la place dont il a besoin (nom le plus long + colonnes),
// entre 40 % et 58 % de la largeur ; le reste va au détail et aux conteneurs.
func (m *Model) leftWidth() int {
	longest := 0
	for _, h := range m.inv.Hosts() {
		longest = max(longest, lipgloss.Width(h.Alias))
	}
	need := 4 + 4 + longest + 2 + 16 + 12 + 14 // cadre, pastille, nom, IP, statut, vue
	return min(max(need, m.w*40/100), m.w*58/100)
}

// panel encadre des lignes déjà à la bonne largeur intérieure (w-4).
func (m *Model) panel(lines []string, w int) string {
	h := m.h - 5 - 2
	for len(lines) < h {
		lines = append(lines, "")
	}
	// Une ligne trop longue serait repliée par lipgloss et décalerait le cadre.
	for i := range lines[:h] {
		lines[i] = ansi.Truncate(lines[i], w-4, "…")
	}
	return stPanel.Width(w).Height(h + 2).Render(strings.Join(lines[:h], "\n"))
}

// ---------- en-tête, recherche, pied ----------

func (m *Model) header() string {
	n, nc := len(m.inv.Hosts()), m.inv.RealClusters()
	sum := plural(n, "hôte", "hôtes") + " · " + plural(nc, "cluster", "clusters")
	if n, known := m.ctrCount(m.inv.Hosts()); known {
		sum += " · " + plural(n, "conteneur", "conteneurs")
	}
	if up, down := m.counts(); up+down > 0 {
		sum += " · " + strconv.Itoa(up) + "/" + strconv.Itoa(n) + " joignables"
	}
	left := stAccent.Render("◆ hop") + "  " + stDim.Render(sum)
	right := stDim.Render("? aide")
	return left + strings.Repeat(" ", max(1, m.w-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

func (m *Model) searchBox() string {
	border := colBorder
	if m.searching {
		border = colAccent
	}
	content := stAccent.Render("/") + " "
	switch {
	case m.query != "":
		content += stBright.Render(m.query)
	case !m.searching:
		content += stDim.Render("chercher : hôte, cluster, IP, #tag, @user, conteneur, image")
	}
	if m.searching {
		content += lipgloss.NewStyle().Background(colKeyChip).Render(" ")
	}
	hint := ""
	if q := strings.TrimSpace(m.query); q != "" {
		n := 0
		for _, r := range m.rows {
			if r.kind == rowHost {
				n++
			}
		}
		hint = stDim.Render(plural(n, "résultat", "résultats")+" · Esc effacer") + "   "
	}
	hint += m.scopePills()
	inner := m.w - 4
	gap := max(1, inner-lipgloss.Width(content)-lipgloss.Width(hint))
	line := ansi.Truncate(content+strings.Repeat(" ", gap)+hint, inner, "…")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(0, 1).Width(m.w).Render(line)
}

// scopePills affiche le filtre Tab : « Tous 12  Joignables 9  Injoignables 3 ».
func (m *Model) scopePills() string {
	up, down := m.counts()
	pills := []struct {
		label string
		n     int
	}{{"Tous", len(m.inv.Hosts())}, {"Joignables", up}, {"Injoignables", down}}
	parts := make([]string, len(pills))
	for i, p := range pills {
		txt := p.label + " " + strconv.Itoa(p.n)
		if scope(i) == m.scope {
			parts[i] = lipgloss.NewStyle().Foreground(colBright).Background(lipgloss.Color("#1f2937")).Bold(true).Render(" " + txt + " ")
		} else {
			parts[i] = stDim.Render(" " + txt + " ")
		}
	}
	return strings.Join(parts, " ")
}

func (m *Model) footer() string {
	if m.toast != "" {
		return ansi.Truncate(stSky.Render("› "+m.toast), m.w, "…")
	}
	var keys [][2]string
	switch {
	case m.form != nil && m.form.kind == formQuit:
		keys = [][2]string{{"y", "quitter"}, {"n Esc", "rester"}}
	case m.form != nil && m.form.kind == formDelete:
		keys = [][2]string{{"y", "confirmer"}, {"n Esc", "annuler"}}
	case m.form != nil:
		keys = [][2]string{{"Tab ↑↓", "champ"}, {"←→", "choix"}, {"⏎", "enregistrer"}, {"Esc", "annuler"}}
	case m.help:
		keys = [][2]string{{"Esc", "fermer l’aide"}}
	case m.searching:
		keys = [][2]string{{"tape", "filtrer"}, {"↑↓", "choisir"}, {"⏎", "ouvrir"}, {"Esc", "effacer / sortir"}}
	case m.pane == paneCtr:
		keys = [][2]string{{"↑↓", "conteneur"}, {"⏎", "shell"}, {"l", "logs"}, {"y", "copier docker exec"}, {"r", "docker ps"}, {"←", "retour"}}
	default:
		keys = [][2]string{{"↑↓", "naviguer"}, {"⏎", "connecter"}, {"→", "conteneurs"}, {"/", "chercher"}, {"p", "ping"}, {"r", "docker ps"}, {"Tab", "filtre"}, {"?", "aide"}, {"q", "quitter"}}
		if m.deps.Sessions != nil {
			keys = append(keys[:len(keys)-2], [2]string{"Ctrl+G", "session"}, keys[len(keys)-2], keys[len(keys)-1])
		}
		if r, ok := m.cur(); ok && r.kind == rowCtr {
			keys = [][2]string{{"⏎", "shell"}, {"l", "logs"}, {"→", "voir dans la liste"}, {"y", "copier docker exec"}, {"←", "nœud"}, {"Esc", "effacer"}}
		}
	}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = stKey.Render(k[0]) + " " + stDim.Render(k[1])
	}
	return ansi.Truncate(strings.Join(parts, stDim.Render(" · ")), m.w, "…")
}

// ---------- arbre ----------

func (m *Model) listLines(w int) []string {
	if len(m.rows) == 0 {
		return []string{"", stDim.Render(" Rien ne correspond.") + "  " + stKey.Render("Esc") + stDim.Render(" effacer")}
	}
	q := strings.ToLower(strings.TrimSpace(m.query))
	end := min(len(m.rows), m.offset+m.listHeight())
	lines := make([]string, 0, end-m.offset)
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.rowLine(m.rows[i], i == m.sel, q, w))
	}
	return lines
}

// cell assemble des morceaux stylés, en ajoutant le fond de sélection si besoin.
type cell struct {
	sel bool
}

func (c cell) st(s lipgloss.Style) lipgloss.Style {
	if c.sel {
		return s.Foreground(colOnSel).Background(colAccent)
	}
	return s
}

// marked surligne la première occurrence de q dans txt.
func (c cell) marked(txt, q string, base lipgloss.Style) string {
	i := -1
	if q != "" {
		i = strings.Index(strings.ToLower(txt), q)
	}
	if i < 0 {
		return c.st(base).Render(txt)
	}
	mark := stMark
	if c.sel {
		mark = lipgloss.NewStyle().Bold(true).Underline(true)
	}
	return c.st(base).Render(txt[:i]) + c.st(mark).Render(txt[i:i+len(q)]) + c.st(base).Render(txt[i+len(q):])
}

func (m *Model) rowLine(r row, sel bool, q string, w int) string {
	c := cell{sel: sel}
	var line string
	if r.kind == rowCtr {
		k := r.k
		label := k.Label()
		line = c.st(stDim).Render("      ↳ ") + c.st(lipgloss.NewStyle().Foreground(colGreen)).Render("▣ ") +
			c.marked(fit(label, max(8, w-30)), q, stText) +
			c.st(stDim).Render("  "+k.Tag+" · "+k.Uptime())
		return pad(c, ansi.Truncate(line, w, "…"), w)
	}
	if r.kind == rowCluster {
		caret := "▾"
		if !m.forcedOpen() && m.collapsed(r.c) {
			caret = "▸"
		}
		name := c.st(stSky.Bold(true)).Render(r.c.Name)
		if r.c.Solo {
			name = c.st(stDim.Bold(true)).Render(r.c.Name)
		} else if q != "" {
			name = c.marked(r.c.Name, q, stSky.Bold(true))
		}
		line = c.st(stDim).Render(caret+" ") + name + c.st(stDim).Render(" · "+strconv.Itoa(len(r.c.Hosts)))
		for _, t := range r.c.Tags {
			line += c.st(stTag).Render("  #" + t)
		}
		txt, col := m.reachSum(r.c.Hosts)
		reach := c.st(lipgloss.NewStyle().Foreground(col)).Render(txt)
		if gap := w - lipgloss.Width(line) - lipgloss.Width(reach); gap >= 2 {
			line += c.st(lipgloss.NewStyle()).Render(strings.Repeat(" ", gap)) + reach
		}
	} else {
		h := r.h
		ipW, stW, lastW := 16, 12, 14
		if w-4-ipW-stW-lastW < 12 { // on garde de la place pour le nom avant tout
			lastW = 0
		}
		nameW := max(8, w-4-ipW-stW-lastW)
		hq := ""
		if r.direct {
			hq = q
		}
		ch, col, txt := statusMark(m.status(h))
		line = c.st(lipgloss.NewStyle().Foreground(col)).Render("  "+ch+" ") +
			pad(c, c.marked(fit(h.Alias, nameW-1), hq, stText), nameW) +
			pad(c, c.marked(fit(h.Addr(), ipW-1), hq, stDim), ipW) +
			pad(c, c.st(lipgloss.NewStyle().Foreground(col)).Render(fit(txt, stW-1)), stW)
		if lastW > 0 {
			line += c.st(stDim).Render(fit(m.lastSeen(h), lastW))
		}
	}
	line = ansi.Truncate(line, w, "…")
	return pad(c, line, w)
}

// pad complète s jusqu'à w colonnes (avec le fond de sélection le cas échéant).
func pad(c cell, s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + c.st(lipgloss.NewStyle()).Render(strings.Repeat(" ", n))
	}
	return s
}

// fit tronque un texte brut à w colonnes.
func fit(s string, w int) string {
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

func (m *Model) detailLines(w int) []string {
	r, ok := m.cur()
	if !ok {
		return []string{stDim.Render("Aucune sélection.")}
	}
	if r.kind == rowCluster {
		return m.clusterDetail(r.c, w)
	}
	return m.hostDetail(r.h, w)
}

func field(label, value string, w int) string {
	return ansi.Truncate(stDim.Render(fmt.Sprintf("%-9s", label))+value, w, "…")
}

func (m *Model) hostDetail(h *inventory.Host, w int) []string {
	parent := h.Cluster.Name
	if h.Cluster.Solo {
		parent = inventory.SoloName
	}
	key := h.IdentityFile
	if key == "" {
		key = stDim.Render("clés par défaut de ssh")
	}
	ch, col, txt := statusMark(m.status(h))
	switch s := m.status(h); s.state {
	case pingUnknown:
		txt = "non testé · p pour pinger"
	case pingDown:
		txt = "injoignable · " + s.reason
	case pingUp:
		txt = "joignable · " + txt
	}
	lines := []string{
		stDim.Render(parent + " ›"),
		stBright.Bold(true).Render(h.Alias) + "  " + lipgloss.NewStyle().Foreground(col).Render(ch+" "+txt),
		stText.Render(h.User+"@"+h.Addr()+":"+h.PortOrDefault()) + stDim.Render(" · vu "+m.lastSeen(h)),
		field("clé", key, w),
	}
	if len(h.Tags) > 0 {
		lines = append(lines, field("tags", stTag.Render("#"+strings.Join(h.Tags, " #")), w))
	}
	lines = append(lines, field("fichier", stDim.Render(m.tilde(h.File)+":"+strconv.Itoa(h.Line)), w))
	return append(lines, m.ctrSection(h, w, m.listHeight()-len(lines))...)
}

func (m *Model) clusterDetail(c *inventory.Cluster, w int) []string {
	title := stDim.Render("cluster")
	if c.Solo {
		title = stDim.Render("groupe automatique")
	}
	sub := plural(len(c.Hosts), "nœud", "nœuds")
	if c.Solo {
		sub = plural(len(c.Hosts), "hôte", "hôtes")
	}
	if rng := ipRange(c.Hosts); rng != "" {
		sub += " · " + rng
	}
	if n, known := m.ctrCount(c.Hosts); known {
		sub += " · " + plural(n, "conteneur", "conteneurs")
	}
	reach, rcol := m.reachSum(c.Hosts)
	lines := []string{
		title,
		stSky.Bold(true).Render(c.Name) + "  " + lipgloss.NewStyle().Foreground(rcol).Render(reach),
		stDim.Render(sub),
	}
	if len(c.Tags) > 0 {
		lines = append(lines, stTag.Render("#"+strings.Join(c.Tags, " #")))
	}
	lines = append(lines, "")
	nameW := 0
	for _, h := range c.Hosts {
		nameW = max(nameW, lipgloss.Width(h.Alias))
	}
	for _, h := range c.Hosts {
		ch, col, txt := statusMark(m.status(h))
		st := lipgloss.NewStyle().Foreground(col)
		l := st.Render(ch+" ") + stText.Render(fmt.Sprintf("%-*s", nameW+2, h.Alias)) +
			stDim.Render(fmt.Sprintf("%-16s", h.Addr())) + st.Render(fmt.Sprintf("%-13s", txt)) + stDim.Render(m.ctrSummary(h))
		lines = append(lines, l)
	}
	hint := "⏎ replier/déplier · p pinger le cluster · r docker ps partout"
	if c.Solo {
		hint = "⏎ replier/déplier · p pinger ces hôtes · r docker ps partout"
	}
	return append(lines, "", ansi.Truncate(stDim.Render(hint), w, "…"))
}

// ipRange résume des IPv4 consécutives d'un même /24 : « 10.200.0.193 → .196 ».
func ipRange(hosts []*inventory.Host) string {
	if len(hosts) < 2 {
		return ""
	}
	var prefix string
	lo, hi := 256, -1
	for _, h := range hosts {
		parts := strings.Split(h.Addr(), ".")
		if len(parts) != 4 {
			return ""
		}
		n, err := strconv.Atoi(parts[3])
		if err != nil {
			return ""
		}
		p := strings.Join(parts[:3], ".")
		if prefix == "" {
			prefix = p
		} else if p != prefix {
			return ""
		}
		lo, hi = min(lo, n), max(hi, n)
	}
	return fmt.Sprintf("%s.%d → .%d", prefix, lo, hi)
}

// ---------- aide ----------

func (m *Model) helpBox() string {
	sections := []struct {
		title string
		keys  [][2]string
	}{
		{"Navigation", [][2]string{{"↑↓  j/k", "monter / descendre"}, {"g / G", "début / fin"}, {"PgUp/PgDn", "page précédente / suivante"}, {"←  h", "remonter au cluster, puis replier"}, {"→  l", "déplier le cluster"}, {"⏎", "se connecter (hôte) · plier/déplier (cluster)"}}},
		{"Recherche", [][2]string{{"/", "chercher : hôte, cluster, IP, #tag, @user, conteneur, image"}, {"↑↓", "choisir un résultat sans quitter la recherche"}, {"Esc", "effacer, puis sortir de la recherche"}, {"Ctrl+U / Ctrl+W", "effacer tout / le dernier mot"}}},
		{"Ping", [][2]string{{"p", "pinger l’hôte, ou tout le cluster sélectionné"}, {"P", "pinger tous les hôtes"}, {"Tab / Maj+Tab", "filtre : tous, joignables, injoignables"}, {"Esc", "revenir au filtre « tous »"}}},
		{"Conteneurs", [][2]string{{"→", "entrer dans les conteneurs de l’hôte"}, {"⏎", "shell dans le conteneur (bash, sinon sh)"}, {"l", "suivre les logs (Ctrl+C pour revenir)"}, {"r", "relancer docker ps (hôte ou cluster)"}, {"y", "copier la commande docker exec"}, {"←  Esc", "revenir à la liste"}}},
		{"Divers", [][2]string{{"y", "copier la commande ssh"}, {"?", "afficher / masquer cette aide"}, {"q  Ctrl+C", "quitter"}}},
		{"Gestion (écrit dans ~/.ssh/config, avec sauvegarde)", [][2]string{{"a", "ajouter un hôte (coller une commande ssh remplit les champs)"}, {"c", "créer un cluster à partir d’une plage d’IP"}, {"e", "éditer, renommer, déplacer"}, {"d", "supprimer (y/n ; k garde les hôtes d’un cluster)"}}},
	}
	if m.deps.Sessions != nil {
		sections = append(sections, struct {
			title string
			keys  [][2]string
		}{"Sessions (onglets)", [][2]string{
			{"⏎ / exec / logs", "ouvrent un onglet, ou rouvrent celui qui existe"},
			{"Ctrl+G", "liste ⇄ dernière session (Esc aussi depuis la liste)"},
			{"Alt+1…9  Alt+0", "onglet n · la liste"},
			{"Maj+PgUp", "remonter dans l’historique d’une session (q pour sortir)"},
			{"Ctrl+D / exit", "fermer la session (retour à la liste)"},
			{"fermer le terminal", "les sessions continuent : relance hop pour les retrouver"},
		}})
	} else {
		sections = append(sections, struct {
			title string
			keys  [][2]string
		}{"Sessions", [][2]string{{"brew install tmux", "pour des onglets et Ctrl+G sans quitter les sessions"}}})
	}
	var b strings.Builder
	var lines []string
	for _, s := range sections {
		lines = append(lines, "", stSky.Bold(true).Render(s.title))
		for _, k := range s.keys {
			lines = append(lines, stKey.Render(fmt.Sprintf("  %-18s", k[0]))+stDim.Render(k[1]))
		}
	}
	// L'aide défile (↑↓) quand elle ne tient pas : en-tête 1, bordures et marges 4, titre 1.
	room := max(3, m.h-5-4-1)
	m.helpOff = min(max(m.helpOff, 0), max(0, len(lines)-room))
	title := stAccent.Render("Raccourcis clavier")
	if len(lines) > room {
		title += stDim.Render("   ↑↓ défiler · " + strconv.Itoa(m.helpOff+room) + "/" + strconv.Itoa(len(lines)))
		lines = lines[m.helpOff : m.helpOff+room]
	}
	b.WriteString(title + "\n" + strings.Join(lines, "\n"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).
		Padding(1, 3).Render(b.String())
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
		return plural(len(s.Containers), "conteneur", "conteneurs")
	}
}
