// Package ui est l'interface Bubble Tea de Hop : arbre cluster › hôtes à gauche,
// détail à droite, recherche « / », connexion par Entrée.
package ui

import (
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/probe"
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
