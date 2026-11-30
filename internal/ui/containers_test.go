package ui

import (
	"errors"

	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/docker"
	"github.com/CJG2/Hop/internal/remote"
)

// fakeDockerPS : ssh-nova-rec1 a le vrai docker ps (19 conteneurs, via sudo), github.com
// n'a pas de shell, VM-OPS-PROD ne répond pas, les autres n'ont aucun conteneur.
func fakeDockerPS(alias string) (*docker.Snapshot, error) {
	switch alias {
	case "ssh-nova-rec1":
		data, err := os.ReadFile("../docker/testdata/nova-rec1.jsonl")
		if err != nil {
			return nil, err
		}
		cs, err := docker.ParsePS(data)
		return &docker.Snapshot{At: now, Sudo: true, Containers: cs}, err
	case "github.com":
		return &docker.Snapshot{At: now, Unavailable: remote.NoShell}, nil
	case "VM-OPS-PROD":
		return nil, errors.New("ssh: connect to host 10.88.7.80 port 22: Operation timed out")
	}
	return &docker.Snapshot{At: now}, nil
}

// onNovaRec1 sélectionne ssh-nova-rec1 et charge ses conteneurs.
func onNovaRec1(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.press("/")
	f.typeText("ssh-nova-rec1")
	f.press("enter") // lance ssh : on ignore la commande
	f.ran = nil
	f.run(f.press("r"))
	if s := f.m.cache.Get("ssh-nova-rec1"); s == nil || len(s.Containers) != 19 {
		t.Fatal("docker ps de ssh-nova-rec1 non chargé")
	}
	return f
}

func TestContainersDetail(t *testing.T) {
	f := onNovaRec1(t)
	s := f.screen()
	for _, want := range []string{"Conteneurs Docker (19)", "à l’instant · r", "kibana #recette", "7.3.1 · rév. 9",
		"iam-v2 #recette", "node-backend", "32786→5601", "32779→80 +1", "6 h", "19 conteneurs", "connecter", "docker ps"} {
		if !strings.Contains(s, want) {
			t.Errorf("écran sans %q", want)
		}
	}
	// Terminal large : l'arbre ne prend que sa place, les ports s'affichent en entier.
	f.m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	s = f.screen()
	for _, want := range []string{"→ entrer", "docker ps · à l’instant · r", "5672→5672 +1", "il y a 3 h"} {
		if !strings.Contains(s, want) {
			t.Errorf("160 colonnes : écran sans %q", want)
		}
	}
	if testing.Verbose() {
		t.Log("\n" + s)
	}
}

func TestContainersPane(t *testing.T) {
	f := onNovaRec1(t)
	f.press("right")
	if f.m.pane != paneCtr || f.m.ctrIdx != 0 {
		t.Fatal("→ sur un hôte donne le focus aux conteneurs")
	}
	f.press("j", "j")
	if f.selected() != "h:ssh-nova-rec1" {
		t.Fatal("j dans les conteneurs ne doit pas bouger la liste de gauche")
	}
	list := f.m.ctrList()
	if f.m.ctrIdx != 2 || list[2].Label() != "iam-v2/node-backend" {
		t.Fatalf("conteneur %d = %s", f.m.ctrIdx, list[f.m.ctrIdx].Label())
	}
	f.press("enter")
	f.press("l")
	f.press("y")
	if strings.Join(f.execs, "|") != "ssh-nova-rec1 true 7f7ec9ec8d1f false|ssh-nova-rec1 true 7f7ec9ec8d1f true" {
		t.Fatalf("exec = %q", f.execs)
	}
	if f.copied[len(f.copied)-1] != "ssh -t ssh-nova-rec1 sudo docker exec -it 7f7ec9ec8d1f sh" {
		t.Fatalf("copie = %q", f.copied)
	}
	f.press("G")
	if list[f.m.ctrIdx].Label() != "ecs-agent" {
		t.Fatal("G va au dernier conteneur (agent ECS, en fin de liste)")
	}
	if !strings.Contains(f.screen(), "ecs-agent") {
		t.Error("la liste défile jusqu'au conteneur sélectionné")
	}
	f.press("left")
	if f.m.pane != paneList {
		t.Fatal("← revient à la liste")
	}
	f.press("right", "esc")
	if f.m.pane != paneList {
		t.Fatal("Esc revient à la liste")
	}

	f.m.Update(execDoneMsg{label: "nova-rec1 › iam-v2/node-backend"})
	if !strings.Contains(f.m.toast, "Shell dans nova-rec1 › iam-v2/node-backend fermé") {
		t.Fatalf("toast = %q", f.m.toast)
	}
}

func TestContainerSearch(t *testing.T) {
	f := onNovaRec1(t)
	f.press("/")
	f.typeText("order-service-back")
	got := strings.Join(visible(f.m), ",")
	want := "c:nova-rec,h:ssh-nova-rec1,k:ssh-nova-rec1:ae49e548822f,k:ssh-nova-rec1:4ea741eb6d65,k:ssh-nova-rec1:c1094aaa4f66"
	if got != want {
		t.Fatalf("recherche → %s", got)
	}
	if f.selected() != "k:ssh-nova-rec1:ae49e548822f" {
		t.Fatalf("la sélection va au premier conteneur trouvé, eu %s", f.selected())
	}
	if !strings.Contains(f.screen(), "↳ ▣ order-service-back/filebeat") {
		t.Errorf("ligne de conteneur absente :\n%s", f.screen())
	}

	// Entrée sur un conteneur trouvé : docker exec direct.
	f.press("down", "enter")
	if strings.Join(f.execs, "|") != "ssh-nova-rec1 true 4ea741eb6d65 false" {
		t.Fatalf("exec = %q", f.execs)
	}

	// Recherche par image ; → ouvre les conteneurs du nœud sur ce conteneur.
	f.press("/", "ctrl+u")
	f.typeText("rabbitmq:3.7")
	f.searchExit()
	if f.selected() != "k:ssh-nova-rec1:64a0d5ecde52" {
		t.Fatalf("recherche par image → %s", f.selected())
	}
	f.press("right")
	if f.m.pane != paneCtr || f.m.ctrList()[f.m.ctrIdx].ID != "64a0d5ecde52" || f.selected() != "h:ssh-nova-rec1" {
		t.Fatal("→ sur un conteneur trouvé ouvre la liste du nœud sur ce conteneur")
	}

	// ← sur un conteneur trouvé remonte au nœud.
	f.press("left", "/", "ctrl+u")
	f.typeText("kibana")
	f.searchExit()
	f.press("left")
	if f.selected() != "h:ssh-nova-rec1" {
		t.Fatalf("← sur un conteneur → %s", f.selected())
	}
}

// searchExit sort de la recherche sans l'effacer (comme Entrée, mais sans action).
func (f *fixture) searchExit() { f.m.searching = false }

func TestFetchErrorsAndUnavailable(t *testing.T) {
	f := newFixture(t)
	f.run(f.press("G", "r")) // github.com
	if s := f.screen(); !strings.Contains(s, "Pas de shell distant utilisable") || !strings.Contains(s, "indisponible") {
		t.Errorf("github.com doit dire « %s »", remote.NoShell)
	}
	f.press("right")
	if f.m.pane != paneList || !strings.Contains(f.m.toast, remote.NoShell) {
		t.Fatalf("→ sans conteneurs : toast = %q", f.m.toast)
	}

	f.press("k", "k") // VM-OPS-PROD
	f.run(f.press("r"))
	if s := f.screen(); !strings.Contains(s, "Docker ps impossible") || !strings.Contains(s, "Operation timed out") {
		t.Error("l'échec de docker ps doit s'afficher")
	}
	// Un hôte injoignable n'est pas réinterrogé par r.
	f.run(f.press("p"))
	f.press("r")
	if !strings.Contains(f.m.toast, "injoignable") {
		t.Fatalf("toast = %q", f.m.toast)
	}
}

func TestAutoDocker(t *testing.T) {
	f := newFixture(t)
	f.m.deps.AutoDocker = true
	// github.com est connu sans shell depuis peu : pas de nouvel essai automatique.
	f.m.cache.Put("github.com", &docker.Snapshot{At: now, Unavailable: remote.NoShell})
	var asked []string
	f.m.deps.DockerPS = func(alias string) (*docker.Snapshot, error) {
		asked = append(asked, alias)
		return fakeDockerPS(alias)
	}
	f.run(f.m.Init())
	got := strings.Join(asked, ",")
	for _, a := range []string{"ssh-nova-prod1", "ssh-nova-prod2", "ssh-nova-rec1", "ssh-nova-rec2"} {
		if !strings.Contains(got, a) {
			t.Errorf("docker ps automatique absent sur %s (%s)", a, got)
		}
	}
	for _, a := range []string{"VM-OPS-PROD", "ssh-static", "github.com"} { // injoignables ou sans shell
		if strings.Contains(got, a) {
			t.Errorf("docker ps automatique ne doit pas viser %s (%s)", a, got)
		}
	}
	if f.m.toast != "" {
		t.Errorf("le ping du lancement est silencieux, toast = %q", f.m.toast)
	}
	if !strings.Contains(f.screen(), "19 conteneurs") {
		t.Error("l'en-tête doit compter les conteneurs")
	}
	// Une seule fois par session.
	asked = nil
	f.run(f.press("P"))
	if len(asked) != 0 {
		t.Errorf("docker ps relancé automatiquement : %v", asked)
	}
}
