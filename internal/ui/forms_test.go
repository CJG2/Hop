package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CJG2/Hop/internal/manage"
	"github.com/CJG2/Hop/internal/sshconfig"
	"github.com/CJG2/Hop/internal/state"
)

type managed struct {
	*fixture
	path string
}

// newManaged : même config que les autres tests, mais dans un vrai fichier modifiable.
func newManaged(t *testing.T) *managed {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".ssh", "config")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr, err := manage.Open(path, sshconfig.Options{Home: home}, filepath.Join(home, "backups"), "carlos")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{dir: filepath.Join(home, "state")}
	f.m = New(mgr.Inventory(), state.Load(f.dir), Deps{
		Now: func() time.Time { return now }, Manager: mgr, DefaultUser: "carlos", Home: home, ToastTTL: 1,
	})
	f.m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	return &managed{fixture: f, path: path}
}

func (e *managed) file(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(e.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddHostForm(t *testing.T) {
	e := newManaged(t)
	e.press("a") // sélection : ssh-nova-prod1
	f := e.m.form
	if f == nil || f.kind != formAddHost {
		t.Fatal("a ouvre le formulaire d'ajout")
	}
	for k, want := range map[string]string{"alias": "ssh-nova-prod3", "host": "10.200.0.195", "user": "ec2-user", "port": "22", "cluster": "nova-prod"} {
		if got := f.get(k); got != want {
			t.Errorf("%s proposé = %q, attendu %q", k, got, want)
		}
	}
	if f.fields[f.focus].key != "alias" {
		t.Error("le curseur commence sur le nom quand il est proposé")
	}
	s := e.screen()
	for _, want := range []string{"Ajouter un hôte", "ssh-nova-prod3", "‹ nova-prod ›", "Nom", "↑↓ ou Tab champ", "Enregistrer"} {
		if !strings.Contains(s, want) {
			t.Errorf("formulaire sans %q", want)
		}
	}
	e.press("enter")
	if e.m.form != nil {
		t.Fatalf("le formulaire doit se fermer : %q", e.m.form.err)
	}
	if !strings.Contains(e.file(t), "    User ec2-user\n\nHost ssh-nova-prod3\n    HostName 10.200.0.195\n    User ec2-user\n\n# hop: tags=recette\nHost ssh-nova-rec1") {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if e.selected() != "h:ssh-nova-prod3" || !strings.Contains(e.m.toast, "ssh-nova-prod3 ajouté à nova-prod") {
		t.Errorf("sélection %s, toast %q", e.selected(), e.m.toast)
	}
}

func TestAddHostPaste(t *testing.T) {
	e := newManaged(t)
	e.press("G", "a") // github.com, sans cluster : rien n'est proposé, on commence par « coller »
	if e.m.form.fields[e.m.form.focus].key != "paste" {
		t.Fatal("sans proposition, le curseur commence sur « coller »")
	}
	e.m.Update(tea.PasteMsg{Content: "ssh -i ~/.ssh/id_rsa_usb -p 2222 admin@10.9.9.9\n"})
	f := e.m.form
	if f.get("host") != "10.9.9.9" || f.get("user") != "admin" || f.get("port") != "2222" || f.get("key") != "~/.ssh/id_rsa_usb" || f.get("alias") != "10.9.9.9" {
		t.Fatalf("champs = %+v", f.fields)
	}
	if !strings.Contains(e.screen(), "4 champs remplis") {
		t.Error("le collage doit dire combien de champs il a remplis")
	}
	// On renomme avant d'enregistrer.
	e.press("tab")
	e.press("ctrl+u")
	e.typeText("ssh-tools")
	e.press("enter")
	if !strings.HasSuffix(e.file(t), "    User git\n\nHost ssh-tools\n    HostName 10.9.9.9\n    User admin\n    Port 2222\n    IdentityFile ~/.ssh/id_rsa_usb\n") {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
}

func TestFormErrors(t *testing.T) {
	e := newManaged(t)
	before := e.file(t)
	e.press("a", "ctrl+u", "enter")
	if e.m.form == nil || !strings.Contains(e.screen(), "✕ Le nom est obligatoire") {
		t.Fatal("l'erreur s'affiche dans le formulaire, qui reste ouvert")
	}
	e.typeText("ssh-nova-rec1") // déjà pris
	e.press("enter")
	if e.m.form == nil || !strings.Contains(e.m.form.err, "existe déjà") {
		t.Fatalf("doublon : %q", e.m.form.err)
	}
	e.press("esc")
	if e.m.form != nil || e.file(t) != before {
		t.Fatal("Esc annule sans rien écrire")
	}
}

func TestNewClusterForm(t *testing.T) {
	e := newManaged(t)
	e.press("c")
	e.typeText("clstaging")
	e.press("tab")
	e.typeText("staging")
	e.press("tab")
	e.typeText("10.200.2.10-12")
	if !strings.Contains(e.screen(), "→ crée 3 hôtes : ssh-clstaging1 … ssh-clstaging3") {
		t.Errorf("aperçu de la plage absent :\n%s", e.screen())
	}
	e.press("enter")
	if e.m.form != nil {
		t.Fatalf("erreur : %q", e.m.form.err)
	}
	if strings.Count(e.file(t), "# hop: tags=staging\nHost ssh-clstaging") != 3 {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if e.selected() != "c:clstaging" || !strings.Contains(e.screen(), "▾ clstaging · 3 hôtes  #staging") {
		t.Errorf("sélection %s\n%s", e.selected(), e.screen())
	}
}

func TestEditHostForm(t *testing.T) {
	e := newManaged(t)
	e.press("j") // ssh-nova-prod2
	e.press("e")
	f := e.m.form
	if f == nil || f.kind != formEditHost || f.get("alias") != "ssh-nova-prod2" || f.get("cluster") != "nova-prod" {
		t.Fatal("e ouvre le formulaire pré-rempli")
	}
	for i := 0; i < 3; i++ {
		e.press("tab")
	}
	e.press("ctrl+u")
	e.typeText("2200") // port
	for i := 0; i < 3; i++ {
		e.press("tab")
	}
	e.press("right") // cluster : nova-prod → nova-rec
	if f.get("cluster") != "nova-rec" {
		t.Fatalf("→ sur le sélecteur : %q", f.get("cluster"))
	}
	e.press("enter")
	if e.m.form != nil {
		t.Fatalf("erreur : %q", e.m.form.err)
	}
	file := e.file(t)
	if !strings.Contains(file, "# hop: cluster=nova-rec\nHost ssh-nova-prod2\n    HostName 10.200.0.194\n    User ec2-user\n    Port 2200\n") {
		t.Fatalf("fichier =\n%s", file)
	}
	if !strings.Contains(file, "# hop: cluster=nova-prod\nHost ssh-nova-prod1") {
		t.Errorf("ssh-nova-prod1, resté seul, doit être épinglé dans nova-prod :\n%s", file)
	}
	if !strings.Contains(e.screen(), "▾ nova-rec · 3") {
		t.Errorf("ssh-nova-prod2 doit apparaître dans nova-rec :\n%s", e.screen())
	}
}

func TestEditClusterForm(t *testing.T) {
	e := newManaged(t)
	e.press("g", "e")
	if e.m.form == nil || e.m.form.kind != formEditCluster {
		t.Fatal("e sur un cluster ouvre son formulaire")
	}
	e.press("ctrl+u")
	e.typeText("production")
	e.press("enter")
	if strings.Count(e.file(t), "# hop: cluster=production\nHost ssh-nova-prod") != 2 {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if e.selected() != "c:production" {
		t.Errorf("sélection = %s", e.selected())
	}
	e.press("G", "e")
	e.press("esc")
	e.press("G", "k", "k", "k", "e") // « sans cluster »
	if e.m.form != nil || !strings.Contains(e.m.toast, "groupe automatique") {
		t.Errorf("« sans cluster » n'est pas éditable : %q", e.m.toast)
	}
}

func TestDeleteForms(t *testing.T) {
	e := newManaged(t)
	e.press("d")
	if s := e.screen(); !strings.Contains(s, "Supprimer l’hôte ssh-nova-prod1 ?") || !strings.Contains(s, "y Supprimer") {
		t.Fatal("d demande confirmation")
	}
	e.press("n")
	if e.m.form != nil || !strings.Contains(e.file(t), "Host ssh-nova-prod1") {
		t.Fatal("n annule")
	}
	e.press("d", "y")
	if strings.Contains(e.file(t), "Host ssh-nova-prod1\n") {
		t.Fatal("y supprime")
	}
	// Cluster : k garde les hôtes dans « sans cluster ».
	e.press("/")
	e.typeText("nova-rec")
	e.press("esc", "esc")
	e.selectKey("c:nova-rec")
	e.press("d")
	if !strings.Contains(e.screen(), "k Garder les hôtes") {
		t.Fatal("la confirmation d'un cluster propose k")
	}
	e.press("k")
	if strings.Count(e.file(t), "# hop: cluster=-") != 2 {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if !strings.Contains(e.screen(), "sans cluster · 5 hôtes") {
		t.Errorf("les hôtes de nova-rec vont dans « sans cluster » :\n%s", e.screen())
	}
}

func TestContainersNotEditable(t *testing.T) {
	f := onNovaRec1(t)
	f.press("right", "e")
	if !strings.Contains(f.m.toast, "gérés par ECS") || f.m.form != nil {
		t.Fatalf("e dans les conteneurs : %q", f.m.toast)
	}
	f.press("d")
	if !strings.Contains(f.m.toast, "ne les supprime pas") {
		t.Fatalf("d dans les conteneurs : %q", f.m.toast)
	}
}

func (f *fixture) selectKey(key string) { f.m.selectKey(key) }
