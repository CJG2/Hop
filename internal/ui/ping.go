package ui

import (
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/probe"
)

type pingState int

const (
	pingUnknown pingState = iota
	pingPending
	pingUp
	pingDown
)

// hostStatus est l'état de joignabilité d'un hôte, en mémoire seulement.
type hostStatus struct {
	state   pingState
	latency time.Duration
	reason  string
	gen     int // numéro du dernier ping lancé, pour ignorer les réponses périmées
}

type pingMsg struct {
	alias string
	gen   int
	res   probe.Result
}

// scope est le filtre de la liste, changé par Tab : tous, joignables, injoignables.
type scope int

const (
	scopeAll scope = iota
	scopeUp
	scopeDown
	scopeCount
)

func (m *Model) status(h *inventory.Host) hostStatus {
	if s, ok := m.statuses[strings.ToLower(h.Alias)]; ok {
		return *s
	}
	return hostStatus{}
}

func (m *Model) statusRef(alias string) *hostStatus {
	k := strings.ToLower(alias)
	s, ok := m.statuses[k]
	if !ok {
		s = &hostStatus{}
		m.statuses[k] = s
	}
	return s
}

// inScope indique si l'hôte passe le filtre Tab.
func (m *Model) inScope(h *inventory.Host) bool {
	switch m.scope {
	case scopeUp:
		return m.status(h).state == pingUp
	case scopeDown:
		return m.status(h).state == pingDown
	}
	return true
}

// ping lance un test sur chaque hôte ; les résultats arrivent un par un (pingMsg).
func (m *Model) ping(hosts []*inventory.Host, label string) tea.Cmd {
	if m.deps.Ping == nil || len(hosts) == 0 {
		return nil
	}
	pingFn := m.deps.Ping
	cmds := make([]tea.Cmd, 0, len(hosts)+1)
	for _, h := range hosts {
		m.pingGen++
		s := m.statusRef(h.Alias)
		s.state, s.gen = pingPending, m.pingGen
		alias, addr, port, gen := h.Alias, h.Addr(), h.PortOrDefault(), m.pingGen
		cmds = append(cmds, func() tea.Msg {
			return pingMsg{alias: alias, gen: gen, res: pingFn(addr, port)}
		})
	}
	m.refresh()
	if label != "" { // label vide : ping silencieux (lancement)
		cmds = append(cmds, m.flash("ping "+label+" · "+plural(len(hosts), "hôte", "hôtes")+"…"))
	}
	return tea.Batch(cmds...)
}

func (m *Model) pingSel() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	if r.kind == rowHost {
		return m.ping([]*inventory.Host{r.h}, r.h.Alias)
	}
	label := "cluster " + r.c.Name
	if r.c.Solo {
		label = "« " + inventory.SoloName + " »"
	}
	return m.ping(r.c.Hosts, label)
}

func (m *Model) pingAll() tea.Cmd { return m.ping(m.inv.Hosts(), "de tous les hôtes") }

func (m *Model) pingDone(msg pingMsg) tea.Cmd {
	s := m.statusRef(msg.alias)
	if s.gen != msg.gen {
		return nil // un ping plus récent est en cours
	}
	if msg.res.Up {
		s.state, s.latency, s.reason = pingUp, msg.res.Latency, ""
	} else {
		s.state, s.reason = pingDown, msg.res.Reason
	}
	m.refresh()
	if msg.res.Up {
		return m.autoFetch(msg.alias)
	}
	return nil
}

func (m *Model) cycleScope(d int) {
	m.scope = (m.scope + scope(d) + scopeCount) % scopeCount
	m.refresh()
}

// ---------- présentation ----------

// statusMark renvoie le symbole, sa couleur et un texte court pour un hôte.
func statusMark(s hostStatus) (string, color.Color, string) {
	switch s.state {
	case pingUp:
		return "●", colGreen, ms(s.latency)
	case pingDown:
		return "●", colRed, "injoignable"
	case pingPending:
		return "◌", colYellow, "ping…"
	}
	return "○", colDim, "—"
}

func ms(d time.Duration) string {
	if d < time.Millisecond {
		return "<1 ms"
	}
	return strconv.Itoa(int(d.Round(time.Millisecond)/time.Millisecond)) + " ms"
}

// reachSum résume la joignabilité d'un groupe d'hôtes : « ● 3/4 joignables »…
func (m *Model) reachSum(hosts []*inventory.Host) (string, color.Color) {
	n, up, down, pend := len(hosts), 0, 0, 0
	for _, h := range hosts {
		switch m.status(h).state {
		case pingUp:
			up++
		case pingDown:
			down++
		case pingPending:
			pend++
		}
	}
	frac := strconv.Itoa(up) + "/" + strconv.Itoa(n)
	switch {
	case n == 0:
		return "vide", colDim
	case pend > 0:
		return "◌ ping… " + strconv.Itoa(up+down) + "/" + strconv.Itoa(n), colYellow
	case up == 0 && down == 0:
		return "p pour pinger", colDim
	case up+down < n:
		return "● " + frac + " ok · " + strconv.Itoa(n-up-down) + " non testés", colYellow
	case up == n:
		return "● " + frac + " joignables", colGreen
	case up == 0:
		return "● 0/" + strconv.Itoa(n) + " joignable", colRed
	}
	return "● " + frac + " joignables", colYellow
}

// counts renvoie le nombre d'hôtes joignables, injoignables et testés.
func (m *Model) counts() (up, down int) {
	for _, h := range m.inv.Hosts() {
		switch m.status(h).state {
		case pingUp:
			up++
		case pingDown:
			down++
		}
	}
	return up, down
}
