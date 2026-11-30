package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/remote"
	"github.com/CJG2/Hop/internal/state"
)

// Un hôte sans docker (ou sans shell) n'est réinterrogé automatiquement qu'après ce délai.
const unavailableTTL = 24 * time.Hour

type pane int

const (
	paneList pane = iota
	paneCtr       // le focus est dans la liste des conteneurs (panneau de droite)
)

type dockerMsg struct {
	alias string
	snap  *docker.Snapshot
	err   error
}

type execDoneMsg struct {
	label string
	logs  bool
	err   error
}

func (m *Model) snapshot(h *inventory.Host) *docker.Snapshot { return m.cache.Get(h.Alias) }

// containers renvoie les conteneurs connus de l'hôte, dans l'ordre d'affichage.
func (m *Model) containers(h *inventory.Host) []docker.Container {
	if s := m.snapshot(h); s != nil {
		return docker.Flatten(s.Groups())
	}
	return nil
}

// fetch lance `docker ps` sur les hôtes (en parallèle, un message par hôte).
func (m *Model) fetch(hosts []*inventory.Host) tea.Cmd {
	if m.deps.DockerPS == nil {
		return nil
	}
	ps := m.deps.DockerPS
	var cmds []tea.Cmd
	for _, h := range hosts {
		alias := h.Alias
		if m.fetching[strings.ToLower(alias)] {
			continue
		}
		m.fetching[strings.ToLower(alias)] = true
		cmds = append(cmds, func() tea.Msg {
			snap, err := ps(alias)
			return dockerMsg{alias: alias, snap: snap, err: err}
		})
	}
	return tea.Batch(cmds...)
}

// autoFetch lance docker ps une fois par session sur un hôte qui vient de répondre au
// ping, sauf s'il est connu pour ne pas avoir docker.
func (m *Model) autoFetch(alias string) tea.Cmd {
	k := strings.ToLower(alias)
	if !m.deps.AutoDocker || m.autoDone[k] {
		return nil
	}
	m.autoDone[k] = true
	h := m.host(alias)
	if h == nil {
		return nil
	}
	if s := m.snapshot(h); s != nil && s.Unavailable != "" && m.deps.Now().Sub(s.At) < unavailableTTL {
		return nil
	}
	return m.fetch([]*inventory.Host{h})
}

func (m *Model) host(alias string) *inventory.Host {
	for _, h := range m.inv.Hosts() {
		if strings.EqualFold(h.Alias, alias) {
			return h
		}
	}
	return nil
}

func (m *Model) dockerDone(msg dockerMsg) {
	k := strings.ToLower(msg.alias)
	delete(m.fetching, k)
	if msg.err != nil {
		m.fetchErr[k] = msg.err.Error()
	} else {
		delete(m.fetchErr, k)
		m.cache.Put(msg.alias, msg.snap)
		if err := m.cache.Save(); err != nil {
			m.deps.OnError(err)
		}
	}
	m.refresh()
	if n := len(m.ctrList()); m.ctrIdx >= n {
		m.ctrIdx = max(0, n-1)
	}
	if m.pane == paneCtr && len(m.ctrList()) == 0 {
		m.pane = paneList
	}
}

// refreshSel relance docker ps sur l'hôte sélectionné, ou sur tous les nœuds du cluster.
func (m *Model) refreshSel() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	hosts := []*inventory.Host{r.h}
	label := r.c.Name
	if r.kind == rowCluster {
		hosts = r.c.Hosts
	} else {
		label = r.h.Alias
		if m.status(r.h).state == pingDown {
			return m.flash("docker ps impossible : " + r.h.Alias + " est injoignable (p pour repinger)")
		}
	}
	return tea.Batch(m.fetch(hosts), m.flash("docker ps sur "+label+"…"))
}

// ---------- panneau des conteneurs ----------

// ctrHost renvoie l'hôte dont les conteneurs sont affichés à droite.
func (m *Model) ctrHost() *inventory.Host {
	r, ok := m.cur()
	if !ok || r.kind == rowCluster {
		return nil
	}
	return r.h
}

func (m *Model) ctrList() []docker.Container {
	if h := m.ctrHost(); h != nil {
		return m.containers(h)
	}
	return nil
}

// enterCtrs donne le focus à la liste des conteneurs (→ sur un hôte ou un conteneur trouvé).
func (m *Model) enterCtrs() tea.Cmd {
	r, ok := m.cur()
	if !ok || r.kind == rowCluster {
		return nil
	}
	list := m.ctrList()
	if len(list) == 0 {
		return m.flash(m.noCtrReason(r.h))
	}
	idx := 0
	if r.kind == rowCtr {
		for i, k := range list {
			if k.ID == r.k.ID {
				idx = i
			}
		}
		m.selectKey(row{kind: rowHost, h: r.h}.key())
	}
	m.pane, m.ctrIdx = paneCtr, idx
	return nil
}

func (m *Model) noCtrReason(h *inventory.Host) string {
	k := strings.ToLower(h.Alias)
	switch s := m.snapshot(h); {
	case m.fetching[k]:
		return "docker ps en cours sur " + h.Alias + "…"
	case m.fetchErr[k] != "":
		return "docker ps impossible : " + m.fetchErr[k]
	case s == nil:
		return "Conteneurs inconnus : r pour lancer docker ps"
	case s.Unavailable != "":
		return h.Alias + " : " + s.Unavailable
	}
	return "Aucun conteneur sur " + h.Alias + " · r pour relancer docker ps"
}

// ctrKey traite les touches quand le focus est dans les conteneurs. false : touche non traitée.
func (m *Model) ctrKey(s string) (tea.Cmd, bool) {
	list := m.ctrList()
	h := m.ctrHost()
	if len(list) == 0 || h == nil {
		m.pane = paneList
		return nil, false
	}
	i := min(max(m.ctrIdx, 0), len(list)-1)
	switch s {
	case "down", "j":
		m.ctrIdx = min(i+1, len(list)-1)
	case "up", "k":
		m.ctrIdx = max(i-1, 0)
	case "home", "g":
		m.ctrIdx = 0
	case "end", "G":
		m.ctrIdx = len(list) - 1
	case "left", "h", "esc":
		m.pane = paneList
	case "right":
	case "enter":
		return m.exec(h, list[i], false), true
	case "l":
		return m.exec(h, list[i], true), true
	case "y":
		return m.copyText(remote.ExecLine(h.Alias, m.sudo(h), list[i].ID)), true
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) sudo(h *inventory.Host) bool {
	s := m.snapshot(h)
	return s != nil && s.Sudo
}

// exec ouvre un shell dans le conteneur, ou suit ses logs, en plein écran.
func (m *Model) exec(h *inventory.Host, k docker.Container, logs bool) tea.Cmd {
	if m.deps.Exec == nil {
		return nil
	}
	if m.status(h).state == pingDown {
		return m.flash(h.Alias + " est injoignable (p pour repinger)")
	}
	label := strings.TrimPrefix(h.Alias, "ssh-") + " › " + k.Label()
	if m.deps.Sessions != nil {
		kind := "exec"
		if logs {
			kind = "logs"
		}
		key := kind + ":" + strings.ToLower(h.Alias) + ":" + k.ID
		return m.openSession(key, session(kind, label), m.deps.Exec(h.Alias, m.sudo(h), k.ID, logs).Args, "")
	}
	return tea.ExecProcess(m.deps.Exec(h.Alias, m.sudo(h), k.ID, logs), func(err error) tea.Msg {
		return execDoneMsg{label: label, logs: logs, err: err}
	})
}

func (m *Model) execDone(msg execDoneMsg) tea.Cmd {
	var exitErr *exec.ExitError
	if msg.err != nil && !(errors.As(msg.err, &exitErr) && exitErr.ExitCode() != 255) {
		return m.flash(msg.label + " : échec de ssh (" + errText(msg.err) + ")")
	}
	if msg.logs {
		return m.flash("Logs de " + msg.label + " fermés")
	}
	return m.flash("Shell dans " + msg.label + " fermé")
}

// ---------- rendu ----------

// ctrSection rend l'en-tête et la liste des conteneurs de l'hôte, sur h lignes au plus.
func (m *Model) ctrSection(host *inventory.Host, w, h int) []string {
	k := strings.ToLower(host.Alias)
	snap := m.snapshot(host)
	focus := m.pane == paneCtr

	title := stBright.Bold(true).Render("Conteneurs")
	var sub string
	var subStyle = stDim
	switch {
	case m.fetching[k]:
		sub, subStyle = "◌ docker ps…", lipgloss.NewStyle().Foreground(colYellow)
	case m.fetchErr[k] != "":
		sub, subStyle = "docker ps impossible : "+m.fetchErr[k], stErr
	case snap == nil:
		sub = "r pour lancer docker ps"
	case snap.Unavailable != "":
		sub = snap.Unavailable
	default:
		sub = "docker ps " + state.Ago(snap.At, m.deps.Now())
		if snap.Sudo {
			sub += " · sudo"
		}
	}
	if snap != nil && snap.Unavailable == "" {
		title += stDim.Render(" · " + strconv.Itoa(len(snap.Containers)))
	}
	chip := lipgloss.NewStyle().Foreground(colKeyChip).Background(colBorder).Render(" → ")
	if focus {
		chip = lipgloss.NewStyle().Foreground(colOnSel).Background(colAccent).Render(" ← ")
	}
	// L'état du docker ps est posé sur le filet de séparation : « ──── docker ps il y a 2 min · sudo ».
	sub = fit(sub, max(0, w-4))
	rule := stDim.Render(strings.Repeat("─", max(2, w-lipgloss.Width(sub)-1))+" ") + subStyle.Render(sub)
	lines := []string{rule, title + " " + chip}
	if snap == nil || len(snap.Containers) == 0 || h <= len(lines) {
		return lines
	}

	// Liste groupée par tâche ECS. sel : index actif (focus) ; passive : conteneur trouvé par la recherche.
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
	groups := snap.Groups()
	nameW := 0
	for _, c := range docker.Flatten(groups) {
		nameW = max(nameW, lipgloss.Width(ctrName(c)))
	}
	var body []string
	target := 0
	idx := 0
	for _, g := range groups {
		body = append(body, groupLine(g, w))
		for _, c := range g.Items {
			if idx == sel || idx == passive {
				target = len(body)
			}
			body = append(body, ctrLine(c, w, nameW, idx == sel, idx == passive))
			idx++
		}
	}
	room := h - len(lines)
	start := 0
	if target >= room {
		start = target - room + 1
	}
	end := min(len(body), start+room)
	return append(lines, body[start:end]...)
}

func groupLine(g docker.Group, w int) string {
	name := stSky.Bold(true).Render(g.Service)
	if g.Standalone {
		name = stSky.Bold(true).Render("hors ECS")
	}
	if g.Env != "" {
		name += " " + stTag.Render(g.Env)
	}
	var meta []string
	if g.Rev != "" {
		meta = append(meta, "rév. "+g.Rev)
	}
	if g.Tag != "" && !g.System {
		meta = append(meta, g.Tag)
	}
	right := stDim.Render(strings.Join(meta, " · "))
	gap := max(1, w-lipgloss.Width(name)-lipgloss.Width(right))
	return name + strings.Repeat(" ", gap) + right
}

func ctrName(k docker.Container) string {
	if k.Standalone {
		return k.Names
	}
	return k.Part
}

// ctrLine rend un conteneur. Le nom passe en priorité (longueur maxi des noms du nœud),
// les ports prennent la place restante et disparaissent si le panneau est trop étroit.
func ctrLine(k docker.Container, w, maxName int, active, passive bool) string {
	c := cell{sel: active}
	dot, col := "▣", colGreen
	switch {
	case !k.Running():
		col = colRed
	case k.Health() == "unhealthy":
		col = colRed
	case k.Health() == "starting":
		col = colYellow
	}
	name := ctrName(k)
	upW := 7
	nameW := min(maxName+2, max(8, w-4-upW))
	portsW := w - 4 - nameW - upW
	if portsW < 8 {
		nameW, portsW = w-4-upW, 0
	}
	base := stText
	if passive {
		base = stBright.Bold(true)
	}
	line := c.st(lipgloss.NewStyle().Foreground(col)).Render("  "+dot+" ") +
		pad(c, c.st(base).Render(fit(name, nameW-1)), nameW) +
		pad(c, c.st(stDim).Render(fit(k.PortsShort(), max(0, portsW-1))), portsW) +
		c.st(stDim).Render(fmt.Sprintf("%*s", upW, fit(k.Uptime(), upW)))
	if passive && !active {
		line = lipgloss.NewStyle().Background(lipgloss.Color("#1f2937")).Render(line)
	}
	return pad(c, line, w)
}

// ctrCount compte les conteneurs connus d'un ensemble d'hôtes.
func (m *Model) ctrCount(hosts []*inventory.Host) (n int, known bool) {
	for _, h := range hosts {
		if s := m.snapshot(h); s != nil && s.Unavailable == "" {
			n += len(s.Containers)
			known = true
		}
	}
	return n, known
}
