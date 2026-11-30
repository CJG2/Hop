package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type fakeSessions struct {
	opened   []string // « clé | nom | argv[0] »
	keys     map[string]bool
	last     int
	killed   bool
	selected []int
	fail     error
}

func (s *fakeSessions) Open(key, kind, name string, argv []string) error {
	if s.fail != nil {
		return s.fail
	}
	if s.keys == nil {
		s.keys = map[string]bool{}
	}
	s.keys[key] = true
	s.opened = append(s.opened, key+" | "+kind+" "+name+" | "+argv[0])
	return nil
}
func (s *fakeSessions) Count() int  { return len(s.keys) }
func (s *fakeSessions) Last() error { s.last++; return nil }
func (s *fakeSessions) Select(n int) error {
	if n > len(s.keys) {
		return errors.New("pas d’onglet " + strconv.Itoa(n))
	}
	s.selected = append(s.selected, n)
	return nil
}
func (s *fakeSessions) KillAll() error { s.killed = true; return nil }

func withSessions(t *testing.T) (*fixture, *fakeSessions) {
	f := newFixture(t)
	s := &fakeSessions{}
	f.m.deps.Sessions = s
	return f, s
}

func TestSessionTabs(t *testing.T) {
	f, s := withSessions(t)
	f.run(f.press("enter")) // ssh-nova-prod1
	if len(s.opened) != 1 || s.opened[0] != "host:ssh-nova-prod1 | host ssh-nova-prod1 | true" {
		t.Fatalf("onglets = %q", s.opened)
	}
	if seen, ok := f.m.st.Seen("ssh-nova-prod1"); !ok || !seen.Equal(now) {
		t.Error("ouvrir une session note la connexion")
	}
	if len(f.ran) != 1 {
		t.Fatal("la commande ssh vient de Deps.SSH")
	}

	// Conteneurs : exec et logs dans leurs propres onglets.
	g := onNovaRec1(t)
	gs := &fakeSessions{}
	g.m.deps.Sessions = gs
	g.press("right", "j", "j")
	g.run(g.press("enter"))
	g.run(g.press("l"))
	want := []string{
		"exec:ssh-nova-rec1:7f7ec9ec8d1f | exec nova-rec1 › iam-v2/node-backend | true",
		"logs:ssh-nova-rec1:7f7ec9ec8d1f | logs nova-rec1 › iam-v2/node-backend | true",
	}
	if strings.Join(gs.opened, "\n") != strings.Join(want, "\n") {
		t.Fatalf("onglets =\n%s", strings.Join(gs.opened, "\n"))
	}
}

func TestSessionOpenError(t *testing.T) {
	f, s := withSessions(t)
	s.fail = errors.New("no server running")
	f.m.Update(f.press("enter")()) // sans exécuter le minuteur qui efface le message
	if !strings.Contains(f.m.toast, "Ouverture de la session impossible : no server running") {
		t.Fatalf("toast = %q", f.m.toast)
	}
	if _, ok := f.m.st.Seen("ssh-nova-prod2"); ok {
		t.Error("pas de connexion notée en cas d'échec")
	}
}

func TestEscBackToSession(t *testing.T) {
	f, s := withSessions(t)
	f.press("esc")
	if s.last != 0 {
		t.Fatal("sans session, Esc ne fait rien")
	}
	f.run(f.press("enter"))
	f.press("/")
	f.typeText("nova-rec")
	f.press("esc", "esc") // efface, puis sort de la recherche
	if s.last != 0 {
		t.Fatal("Esc efface d'abord la recherche")
	}
	f.press("esc")
	if s.last != 1 {
		t.Fatal("Esc depuis la liste, sans rien à effacer : retour à la dernière session")
	}
}

func TestQuitConfirm(t *testing.T) {
	f, s := withSessions(t)
	// Sans session : q quitte directement.
	if cmd := f.press("q"); cmd == nil || cmd() != tea.Quit() {
		t.Fatal("q sans session doit quitter")
	}
	f.run(f.press("enter"))
	f.run(f.press("j", "enter"))
	if cmd := f.press("q"); cmd != nil {
		t.Fatal("avec des sessions, q demande confirmation")
	}
	sc := f.screen()
	if !strings.Contains(sc, "2 sessions SSH sont ouvertes") || !strings.Contains(sc, "ferme simplement la fenêtre") {
		t.Fatalf("confirmation :\n%s", sc)
	}
	f.press("n")
	if f.m.form != nil || s.killed {
		t.Fatal("n annule")
	}
	f.press("ctrl+c")
	if f.m.form == nil {
		t.Fatal("Ctrl+C demande aussi confirmation")
	}
	cmd := f.press("y")
	if !s.killed || cmd == nil || cmd() != tea.Quit() {
		t.Fatal("y ferme les sessions et quitte")
	}
}

func TestHelpFitsAndScrolls(t *testing.T) {
	f, _ := withSessions(t)
	// Terminal bas : l'aide ne tient pas, elle défile.
	f.m.Update(tea.WindowSizeMsg{Width: 110, Height: 16})
	f.press("?")
	lines := strings.Split(f.screen(), "\n")
	if len(lines) != 16 {
		t.Fatalf("l'aide doit tenir dans le terminal : %d lignes\n%s", len(lines), f.screen())
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > 110 {
			t.Fatalf("ligne trop large : %q", l)
		}
	}
	if strings.Contains(f.screen(), "fenêtre fermée") {
		t.Fatal("la fin de l'aide n'est visible qu'en défilant")
	}
	for i := 0; i < 60; i++ {
		f.press("j")
	}
	if !strings.Contains(f.screen(), "fenêtre fermée") {
		t.Fatalf("en bas de l'aide :\n%s", f.screen())
	}
	f.press("esc")
	if f.m.help || f.m.helpOff != 0 {
		t.Fatal("Esc ferme l'aide et remet le défilement à zéro")
	}
}

func TestShiftNumberSelectsTab(t *testing.T) {
	f, s := withSessions(t)
	f.run(f.press("enter"))      // onglet 1 : ssh-nova-prod1
	f.run(f.press("j", "enter")) // onglet 2 : ssh-nova-prod2
	f.press("2")                 // Maj+2 en AZERTY
	f.press("é")                 // la même touche sans Maj (après Ctrl+G depuis une session)
	f.press("@")                 // Maj+2 en QWERTY
	f.press("&")                 // touche 1 sans Maj en AZERTY
	if fmt.Sprint(s.selected) != "[2 2 2 1]" {
		t.Fatalf("onglets choisis = %v", s.selected)
	}
	// Onglet inexistant : on le dit.
	f.m.Update(keyMsg("7"))
	if !strings.Contains(f.m.toast, "Pas d’onglet 7") {
		t.Fatalf("toast = %q", f.m.toast)
	}
	// Dans la recherche, les chiffres s'écrivent (IP…), ils ne changent pas d'onglet.
	f.press("/")
	f.typeText("10.200.0.19")
	if len(s.selected) != 4 || f.m.query != "10.200.0.19" {
		t.Fatalf("recherche : %v %q", s.selected, f.m.query)
	}
	// Sans tmux, les chiffres ne font rien.
	g := newFixture(t)
	if cmd := g.press("2"); cmd != nil {
		t.Fatal("sans sessions, Maj+n ne fait rien")
	}
}
