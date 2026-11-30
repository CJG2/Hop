// Package ui est l'interface Bubble Tea de Hop : arbre cluster › hôtes à gauche,
// détail à droite, recherche « / », connexion par Entrée.
package ui

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/probe"
	"github.com/CJG2/Hop/internal/remote"
	"github.com/CJG2/Hop/internal/state"
)

// Deps regroupe ce qui touche au monde extérieur, pour pouvoir le remplacer en test.
type Deps struct {
	Now      func() time.Time
	SSH      func(alias string) *exec.Cmd         // commande lancée par Entrée sur un hôte
	Copy     func(text string) error              // presse-papiers ; une erreur bascule sur OSC 52
	Ping     func(host, port string) probe.Result // test de joignabilité (bloquant)
	DockerPS func(alias string) (*docker.Snapshot, error)
	Exec     func(alias string, sudo bool, id string, logs bool) *exec.Cmd // docker exec / logs
	Cache    *docker.Cache                                                 // derniers docker ps connus
	// AutoDocker : au lancement, pinger tous les hôtes puis lancer docker ps sur ceux qui répondent.
	AutoDocker  bool
	Manager     Manager // ajout / édition / suppression (nil : lecture seule)
	DefaultUser string  // utilisateur local, proposé pour un nouvel hôte
	// Sessions ouvre les sessions dans des onglets (tmux) ; nil : plein écran puis retour.
	Sessions Sessions
	InTmux   bool          // Hop tourne dans son tmux (le fond est posé par tmux)
	Home     string        // pour afficher « ~ » dans les chemins
	OnError  func(error)   // erreurs non bloquantes (sauvegarde de l'état…)
	ToastTTL time.Duration // durée d'affichage des messages (défaut 3 s)
}

type Model struct {
	inv  *inventory.Inventory
	st   *state.State
	deps Deps

	rows   []row
	sel    int // index dans rows, -1 si vide
	selKey string
	offset int // première ligne visible de l'arbre

	query     string
	searching bool
	help      bool
	scope     scope

	statuses map[string]*hostStatus // alias en minuscules → joignabilité
	pingGen  int

	cache    *docker.Cache
	fetching map[string]bool   // docker ps en cours
	fetchErr map[string]string // dernier échec de docker ps
	autoDone map[string]bool   // docker ps automatique déjà lancé dans cette session
	pane     pane
	ctrIdx   int

	form    *form // formulaire ouvert (ajout, édition, confirmation de suppression)
	helpOff int   // défilement de l'aide

	toast   string
	toastID int

	w, h int
}

// Sessions gère les onglets de sessions (implémenté par session.Tmux).
type Sessions interface {
	Open(key, kind, name string, argv []string) error
	Count() int
	Last() error
	Select(n int) error // onglet n (1 = première session)
	KillAll() error
}

type sessionMsg struct {
	alias string
	err   error
}

type sshDoneMsg struct {
	alias string
	err   error
}

type toastDoneMsg struct{ id int }

// New prépare le modèle. Le premier hôte est sélectionné.
func New(inv *inventory.Inventory, st *state.State, deps Deps) *Model {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.OnError == nil {
		deps.OnError = func(error) {}
	}
	if deps.ToastTTL == 0 {
		deps.ToastTTL = 3 * time.Second
	}
	if deps.Cache == nil {
		deps.Cache = docker.NewCache()
	}
	m := &Model{
		inv: inv, st: st, deps: deps, w: 100, h: 30,
		statuses: map[string]*hostStatus{}, cache: deps.Cache,
		fetching: map[string]bool{}, fetchErr: map[string]string{}, autoDone: map[string]bool{},
	}
	m.refresh()
	for i, r := range m.rows {
		if r.kind == rowHost {
			m.setSel(i)
			break
		}
	}
	return m
}

// Init pingue tous les hôtes au lancement si AutoDocker est actif ; docker ps suit
// automatiquement sur ceux qui répondent.
func (m *Model) Init() tea.Cmd {
	if !m.deps.AutoDocker {
		return nil
	}
	return m.ping(m.inv.Hosts(), "")
}

// ---------- lignes et sélection ----------

func (m *Model) collapsed(c *inventory.Cluster) bool { return m.st.IsCollapsed(c.Name) }

// forcedOpen : pendant une recherche ou un filtre, tous les clusters sont dépliés.
func (m *Model) forcedOpen() bool { return m.query != "" || m.scope != scopeAll }

// refresh recalcule les lignes et replace la sélection.
func (m *Model) refresh() {
	var keep func(*inventory.Host) bool
	if m.scope != scopeAll {
		keep = m.inScope
	}
	m.rows = buildRows(m.inv, m.query, m.collapsed, keep, m.containers)
	m.setSel(pickIndex(m.rows, m.selKey, m.sel, strings.TrimSpace(m.query) != ""))
}

func (m *Model) setSel(i int) {
	if len(m.rows) == 0 {
		m.sel, m.selKey = -1, ""
		return
	}
	m.sel = min(max(i, 0), len(m.rows)-1)
	if key := m.rows[m.sel].key(); key != m.selKey {
		m.selKey = key
		m.pane, m.ctrIdx = paneList, 0
	}
	m.keepVisible()
}

func (m *Model) cur() (row, bool) {
	if m.sel < 0 || m.sel >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.sel], true
}

func (m *Model) selectKey(key string) {
	for i, r := range m.rows {
		if r.key() == key {
			m.setSel(i)
			return
		}
	}
}

func (m *Model) keepVisible() {
	lh := m.listHeight()
	if m.sel < m.offset {
		m.offset = m.sel
	}
	if m.sel >= m.offset+lh {
		m.offset = m.sel - lh + 1
	}
	m.offset = max(0, min(m.offset, len(m.rows)-lh))
}

func (m *Model) setCollapsed(c *inventory.Cluster, v bool) {
	if v == m.collapsed(c) {
		return
	}
	m.st.SetCollapsed(c.Name, v)
	if err := m.st.Save(); err != nil {
		m.deps.OnError(err)
	}
	m.refresh()
}

// ---------- mise à jour ----------

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.keepVisible()
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		switch {
		case m.form != nil:
			m.formPaste(msg.Content)
		case m.searching:
			m.typed(m.query + strings.TrimSpace(msg.Content))
		}
	case sshDoneMsg:
		return m, m.sshDone(msg)
	case sessionMsg:
		return m, m.sessionOpened(msg)
	case pingMsg:
		return m, m.pingDone(msg)
	case dockerMsg:
		m.dockerDone(msg)
	case execDoneMsg:
		return m, m.execDone(msg)
	case toastDoneMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
	}
	return m, nil
}

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" && m.form == nil {
		return m.quit()
	}
	if m.form != nil {
		return m.formKey(k)
	}
	if m.help {
		switch s {
		case "esc", "?", "q", "enter":
			m.help, m.helpOff = false, 0
		case "down", "j":
			m.helpOff++
		case "up", "k":
			m.helpOff--
		case "pgdown", "space":
			m.helpOff += 10
		case "pgup":
			m.helpOff -= 10
		}
		return nil
	}
	if m.searching {
		return m.searchKey(k)
	}
	if m.pane == paneCtr {
		if cmd, ok := m.ctrKey(s); ok {
			return cmd
		}
	}
	switch s {
	case "q":
		return m.quit()
	case "down", "j":
		m.setSel(m.sel + 1)
	case "up", "k":
		m.setSel(m.sel - 1)
	case "pgdown", "ctrl+f":
		m.setSel(m.sel + m.listHeight())
	case "pgup", "ctrl+b":
		m.setSel(m.sel - m.listHeight())
	case "home", "g":
		m.setSel(0)
	case "end", "G":
		m.setSel(len(m.rows) - 1)
	case "left", "h":
		m.left()
	case "right":
		return m.right()
	case "l":
		if r, ok := m.cur(); ok && r.kind == rowCtr {
			return m.exec(r.h, r.k, true)
		}
		return m.right()
	case "r":
		return m.refreshSel()
	case "a":
		return m.openAddHost()
	case "c":
		return m.openNewCluster()
	case "e":
		return m.openEdit()
	case "d", "delete":
		return m.openDelete()
	case "enter":
		return m.enter()
	case "/":
		m.searching = true
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "&", "é", "\"", "'", "(", "§", "è", "!", "ç", "@", "#", "$", "%", "^", "*":
		return m.selectTab(k)
	case "?":
		m.help = true
	case "y":
		return m.copy()
	case "p":
		return m.pingSel()
	case "P":
		return m.pingAll()
	case "tab":
		m.cycleScope(1)
	case "shift+tab":
		m.cycleScope(-1)
	case "esc":
		if m.query != "" {
			m.setQuery("")
		} else if m.scope != scopeAll {
			m.scope = scopeAll
			m.refresh()
		} else if m.deps.Sessions != nil && m.deps.Sessions.Count() > 0 {
			if err := m.deps.Sessions.Last(); err != nil {
				return m.flash("Retour à la session impossible : " + err.Error())
			}
		}
	}
	return nil
}

func (m *Model) searchKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		if m.query != "" {
			m.setQuery("")
		} else {
			m.searching = false
		}
	case "enter":
		m.searching = false
		return m.enter()
	case "down", "ctrl+n":
		m.setSel(m.sel + 1)
	case "up", "ctrl+p":
		m.setSel(m.sel - 1)
	case "backspace":
		if r := []rune(m.query); len(r) > 0 {
			m.typed(string(r[:len(r)-1]))
		}
	case "ctrl+u":
		m.typed("")
	case "ctrl+w":
		q := strings.TrimRight(m.query, " ")
		if i := strings.LastIndex(q, " "); i >= 0 {
			m.typed(q[:i+1])
		} else {
			m.typed("")
		}
	default:
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			m.typed(m.query + k.Text)
		}
	}
	return nil
}

// typed applique une frappe dans la recherche : la sélection saute au premier résultat.
func (m *Model) typed(q string) {
	m.query = q
	m.selKey = ""
	m.refresh()
}

// setQuery change la recherche en gardant la ligne sélectionnée si elle reste visible.
func (m *Model) setQuery(q string) {
	m.query = q
	m.refresh()
}

func (m *Model) left() {
	r, ok := m.cur()
	if !ok {
		return
	}
	if r.kind == rowCtr {
		m.selectKey(row{kind: rowHost, h: r.h}.key())
	} else if r.kind == rowHost {
		m.selectKey(row{kind: rowCluster, c: r.c}.key())
	} else if !m.forcedOpen() && !m.collapsed(r.c) {
		m.setCollapsed(r.c, true)
	}
}

func (m *Model) right() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	if r.kind == rowCluster {
		if !m.forcedOpen() && m.collapsed(r.c) {
			m.setCollapsed(r.c, false)
		} else {
			m.setSel(m.sel + 1)
		}
		return nil
	}
	return m.enterCtrs()
}

func (m *Model) enter() tea.Cmd {
	r, ok := m.cur()
	if !ok {
		return nil
	}
	if r.kind == rowCluster {
		if !m.forcedOpen() {
			m.setCollapsed(r.c, !m.collapsed(r.c))
		}
		return nil
	}
	if r.kind == rowCtr {
		return m.exec(r.h, r.k, false)
	}
	return m.connect(r.h)
}

// ---------- connexion ----------

func (m *Model) connect(h *inventory.Host) tea.Cmd {
	alias := h.Alias
	if m.query != "" {
		m.selKey = row{kind: rowHost, h: h}.key()
		m.setQuery("")
	}
	if m.deps.Sessions != nil {
		return m.openSession("host:"+strings.ToLower(alias), "host", alias, m.deps.SSH(alias).Args, alias)
	}
	return tea.ExecProcess(m.deps.SSH(alias), func(err error) tea.Msg {
		return sshDoneMsg{alias: alias, err: err}
	})
}

// openSession ouvre (ou rouvre) un onglet ; alias non vide : on note la connexion.
func (m *Model) openSession(key, kind, name string, argv []string, alias string) tea.Cmd {
	s := m.deps.Sessions
	return func() tea.Msg { return sessionMsg{alias: alias, err: s.Open(key, kind, name, argv)} }
}

func (m *Model) sessionOpened(msg sessionMsg) tea.Cmd {
	if msg.err != nil {
		return m.flash("Ouverture de la session impossible : " + msg.err.Error())
	}
	if msg.alias != "" {
		m.st.MarkSeen(msg.alias, m.deps.Now())
		if err := m.st.Save(); err != nil {
			m.deps.OnError(err)
		}
	}
	return nil
}

// quit ferme Hop ; avec des sessions ouvertes, on demande confirmation (elles seront fermées).
func (m *Model) quit() tea.Cmd {
	if m.deps.Sessions != nil {
		if n := m.deps.Sessions.Count(); n > 0 {
			m.form = &form{kind: formQuit, title: "Quitter hop", delCount: n}
			return nil
		}
	}
	return tea.Quit
}

// sshDone traite le retour de ssh. Le code 255 est l'erreur de ssh lui-même ; les
// autres codes sont ceux de la dernière commande du shell distant.
func (m *Model) sshDone(msg sshDoneMsg) tea.Cmd {
	var exitErr *exec.ExitError
	if msg.err != nil && !(errors.As(msg.err, &exitErr) && exitErr.ExitCode() != 255) {
		return m.flash("ssh " + msg.alias + " a échoué : " + errText(msg.err))
	}
	m.st.MarkSeen(msg.alias, m.deps.Now())
	// La session a abouti : l'hôte est joignable, même sans ping.
	if s := m.statusRef(msg.alias); s.state != pingUp {
		s.state, s.reason = pingUp, ""
		m.refresh()
	}
	if err := m.st.Save(); err != nil {
		m.deps.OnError(err)
	}
	return m.flash("Connexion à " + msg.alias + " fermée")
}

func errText(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "code " + strconv.Itoa(exitErr.ExitCode())
	}
	return err.Error()
}

// ---------- presse-papiers ----------

func (m *Model) copy() tea.Cmd {
	r, ok := m.cur()
	switch {
	case !ok || r.kind == rowCluster:
		return m.flash("Sélectionne un hôte ou un conteneur pour copier sa commande")
	case r.kind == rowCtr:
		return m.copyText(remote.ExecLine(r.h.Alias, m.sudo(r.h), r.k.ID))
	}
	return m.copyText("ssh " + r.h.Alias)
}

func (m *Model) copyText(text string) tea.Cmd {
	if m.deps.Copy == nil || m.deps.Copy(text) != nil {
		// Pas d'outil de presse-papiers local : on passe par le terminal (OSC 52).
		return tea.Batch(tea.SetClipboard(text), m.flash("Copié : "+text))
	}
	return m.flash("Copié : " + text)
}

// ---------- toasts ----------

func (m *Model) flash(text string) tea.Cmd {
	m.toastID++
	m.toast = text
	id := m.toastID
	return tea.Tick(m.deps.ToastTTL, func(time.Time) tea.Msg { return toastDoneMsg{id: id} })
}

// Touches de la rangée des chiffres, pour l'onglet n (index + 1) :
//   - AZERTY : le chiffre avec Maj, la touche seule sans Maj (& é " ' ( § è ! ç) ;
//   - QWERTY : les symboles de Maj+chiffre qui ne prêtent pas à confusion avec l'AZERTY.
var (
	azertyRow = []string{"&", "é", "\"", "'", "(", "§", "è", "!", "ç"}
	qwertyRow = []string{"", "@", "#", "$", "%", "^", "", "*", ""}
)

// selectTab ouvre l'onglet n depuis la liste. Depuis une session : Ctrl+G (retour à la
// liste) puis la touche n — dans une session, ces touches restent au shell distant.
func (m *Model) selectTab(k tea.KeyPressMsg) tea.Cmd {
	if m.deps.Sessions == nil {
		return nil
	}
	key := k.Text
	if key == "" {
		key = k.String()
	}
	n := 0
	if len(key) == 1 && key >= "1" && key <= "9" {
		n = int(key[0] - '0')
	}
	for i := range azertyRow {
		if key == azertyRow[i] || key == qwertyRow[i] {
			n = i + 1
		}
	}
	if n <= 0 {
		return nil
	}
	if err := m.deps.Sessions.Select(n); err != nil {
		return m.flash(errMessage(err))
	}
	return nil
}
