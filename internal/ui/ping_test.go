package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/probe"
)

// fakePing : les 10.88.x sont injoignables (comme dans le prototype), le reste répond en 12 ms.
func fakePing(host, _ string) probe.Result {
	if strings.HasPrefix(host, "10.88.") {
		return probe.Result{Reason: "délai dépassé"}
	}
	return probe.Result{Up: true, Latency: 12 * time.Millisecond}
}

// run exécute une commande et réinjecte ses messages dans le modèle, récursivement.
func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			f.run(c)
		}
	case nil:
	default:
		_, next := f.m.Update(msg)
		f.run(next)
	}
}

func (f *fixture) state(alias string) pingState {
	return f.m.statuses[strings.ToLower(alias)].state
}

func TestPingHost(t *testing.T) {
	f := newFixture(t)
	cmd := f.press("p")
	if f.state("ssh-nova-prod1") != pingPending || !strings.Contains(f.screen(), "ping…") {
		t.Fatal("l'hôte doit passer en « ping… » avant la réponse")
	}
	if _, ok := f.m.statuses["ssh-nova-prod2"]; ok {
		t.Fatal("p sur un hôte ne pingue que lui")
	}
	f.run(cmd)
	if f.state("ssh-nova-prod1") != pingUp {
		t.Fatal("ssh-nova-prod1 doit être joignable")
	}
	s := f.screen()
	for _, want := range []string{"● ssh-nova-prod1", "12 ms", "joignable · 12 ms", "● 1/2 ok · 1 non testés", "1/7 joignables"} {
		if !strings.Contains(s, want) {
			t.Errorf("écran sans %q\n%s", want, s)
		}
	}
}

func TestPingClusterAndAll(t *testing.T) {
	f := newFixture(t)
	f.run(f.press("g", "p")) // g = cluster nova-prod
	if f.state("ssh-nova-prod1") != pingUp || f.state("ssh-nova-prod2") != pingUp {
		t.Fatal("p sur un cluster pingue tous ses nœuds")
	}
	if !strings.Contains(f.screen(), "● 2/2 joignables") {
		t.Error("le cluster doit afficher « 2/2 joignables »")
	}
	if _, ok := f.m.statuses["ssh-nova-rec1"]; ok {
		t.Fatal("les autres clusters ne sont pas pingués")
	}

	f.run(f.press("P"))
	if f.state("VM-OPS-PROD") != pingDown || f.state("github.com") != pingUp {
		t.Fatal("P doit pinger tous les hôtes")
	}
	s := f.screen()
	for _, want := range []string{"5/7 joignables", "● 1/3 joignables", "injoignable", "Joignables 5", "Injoignables 2"} {
		if !strings.Contains(s, want) {
			t.Errorf("écran sans %q", want)
		}
	}
	f.press("G", "k", "k") // VM-OPS-PROD
	if f.selected() != "h:vm-ops-prod" || !strings.Contains(f.screen(), "injoignable · délai dépassé") {
		t.Errorf("le détail doit donner la raison :\n%s", f.screen())
	}
}

func TestScopeFilter(t *testing.T) {
	f := newFixture(t)
	f.run(f.press("P"))
	f.press("G") // github.com, joignable

	f.press("tab")
	if f.m.scope != scopeUp {
		t.Fatal("Tab → joignables")
	}
	for _, r := range f.m.rows {
		if r.kind == rowHost && f.state(r.h.Alias) != pingUp {
			t.Fatalf("%s affiché avec le filtre joignables", r.h.Alias)
		}
	}
	if f.selected() != "h:github.com" {
		t.Fatalf("la sélection doit rester sur github.com, eu %s", f.selected())
	}

	f.press("tab")
	if got := strings.Join(visible(f.m), ","); got != "c:sans cluster,h:vm-ops-prod,h:ssh-static" {
		t.Fatalf("filtre injoignables → %s", got)
	}
	if f.selected() == "h:github.com" || f.selected() == "" {
		t.Fatal("la sélection doit se replacer sur une ligne visible")
	}

	f.press("tab")
	if f.m.scope != scopeAll {
		t.Fatal("Tab boucle sur « tous »")
	}
	f.press("shift+tab")
	if f.m.scope != scopeDown {
		t.Fatal("Maj+Tab recule")
	}
	f.press("esc")
	if f.m.scope != scopeAll {
		t.Fatal("Esc revient à « tous »")
	}

	// Un cluster replié est déplié pendant un filtre, et ←/⏎ ne le replient pas.
	f.press("g", "left")
	f.press("tab")
	if len(f.m.rows) < 3 || f.m.rows[1].kind != rowHost {
		t.Fatal("le filtre doit montrer les hôtes des clusters repliés")
	}
	f.press("g", "enter")
	if f.m.rows[1].kind != rowHost {
		t.Fatal("⏎ ne replie pas pendant un filtre")
	}
}

func TestPingStaleResult(t *testing.T) {
	f := newFixture(t)
	f.press("p")
	first := f.m.statuses["ssh-nova-prod1"].gen
	f.press("p")
	// La réponse du premier ping arrive après le second lancement : ignorée.
	f.m.Update(pingMsg{alias: "ssh-nova-prod1", gen: first, res: probe.Result{Reason: "délai dépassé"}})
	if f.state("ssh-nova-prod1") != pingPending {
		t.Fatal("une réponse périmée ne doit pas écraser le ping en cours")
	}
	f.m.Update(pingMsg{alias: "ssh-nova-prod1", gen: first + 1, res: probe.Result{Up: true}})
	if f.state("ssh-nova-prod1") != pingUp {
		t.Fatal("la réponse du dernier ping doit être prise en compte")
	}
}

func TestSessionMarksUp(t *testing.T) {
	f := newFixture(t)
	f.m.Update(sshDoneMsg{alias: "ssh-nova-rec1"})
	if f.state("ssh-nova-rec1") != pingUp {
		t.Fatal("une session réussie rend l'hôte joignable")
	}
}
