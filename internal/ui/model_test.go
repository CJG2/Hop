package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
	"github.com/CJG2/Hop/internal/state"
)

const conf = `Host VM-OPS-PROD
    HostName 10.88.7.80
    User example

Host ssh-static
    HostName 10.88.7.71
    User example

Host ssh-nova-prod1
    HostName 10.200.0.193
    User ec2-user

Host ssh-nova-prod2
    HostName 10.200.0.194
    User ec2-user

# hop: tags=recette
Host ssh-nova-rec1
    HostName 10.200.1.209
    User ec2-user

# hop: tags=recette
Host ssh-nova-rec2
    HostName 10.200.1.210
    User ec2-user

Host github.com
    User git
`

var now = time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)

type fixture struct {
	m      *Model
	ran    []string // alias passés à ssh
	execs  []string // docker exec / logs lancés : « alias sudo id logs »
	copied []string
	dir    string // répertoire d'état
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg := &sshconfig.Config{Files: []*sshconfig.File{sshconfig.Parse("/home/c/.ssh/config", []byte(conf))}}
	inv := inventory.Build(cfg.Hosts(), "carlos")
	f := &fixture{dir: filepath.Join(t.TempDir(), "hop")}
	st := state.Load(f.dir)
	st.MarkSeen("ssh-nova-prod1", now.Add(-3*time.Hour))
	f.m = New(inv, st, Deps{
		Now:      func() time.Time { return now },
		SSH:      func(a string) *exec.Cmd { f.ran = append(f.ran, a); return exec.Command("true") },
		Copy:     func(s string) error { f.copied = append(f.copied, s); return nil },
		Ping:     fakePing,
		DockerPS: fakeDockerPS,
		Exec: func(alias string, sudo bool, id string, logs bool) *exec.Cmd {
			f.execs = append(f.execs, fmt.Sprint(alias, " ", sudo, " ", id, " ", logs))
			return exec.Command("true")
		},
		Home: "/home/c",
		// Messages éphémères quasi instantanés, pour pouvoir exécuter les commandes en test.
		ToastTTL: time.Millisecond,
	})
	f.m.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
	return f
}

// press envoie des touches : "j", "enter", "esc", "/"… ; les mots entre guillemets sont tapés.
func (f *fixture) press(keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = f.m.Update(keyMsg(k))
	}
	return cmd
}

func (f *fixture) typeText(s string) {
	for _, r := range s {
		f.m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

func (f *fixture) selected() string {
	r, ok := f.m.cur()
	if !ok {
		return ""
	}
	return r.key()
}

func (f *fixture) screen() string { return ansi.Strip(f.m.render()) }

func visible(m *Model) []string {
	var out []string
	for _, r := range m.rows {
		out = append(out, r.key())
	}
	return out
}

func TestNavigation(t *testing.T) {
	f := newFixture(t)
	if got := f.selected(); got != "h:ssh-nova-prod1" {
		t.Fatalf("sélection initiale = %s, attendu le premier hôte", got)
	}
	f.press("j")
	if f.selected() != "h:ssh-nova-prod2" {
		t.Fatalf("j → %s", f.selected())
	}
	f.press("G")
	if f.selected() != "h:github.com" {
		t.Fatalf("G → %s", f.selected())
	}
	f.press("g")
	if f.selected() != "c:nova-prod" {
		t.Fatalf("g → %s", f.selected())
	}

	// ← sur un hôte remonte au cluster ; ← sur le cluster le replie ; → le déplie.
	f.press("j", "left")
	if f.selected() != "c:nova-prod" {
		t.Fatalf("← depuis un hôte → %s", f.selected())
	}
	f.press("left")
	if len(f.m.rows) != 2+3+3 || !f.m.st.IsCollapsed("nova-prod") {
		t.Fatalf("nova-prod doit être replié : %v", visible(f.m))
	}
	f.press("right")
	if f.m.st.IsCollapsed("nova-prod") || f.selected() != "c:nova-prod" {
		t.Fatal("→ doit déplier nova-prod en restant dessus")
	}
	f.press("right")
	if f.selected() != "h:ssh-nova-prod1" {
		t.Fatalf("→ sur un cluster déplié descend au premier hôte, eu %s", f.selected())
	}
	// Entrée sur un cluster plie/déplie.
	f.press("left", "enter")
	if !f.m.st.IsCollapsed("nova-prod") {
		t.Fatal("⏎ sur un cluster doit le replier")
	}
	// Le repli est enregistré.
	if !state.Load(f.dir).IsCollapsed("nova-prod") {
		t.Fatal("le repli doit être enregistré dans l'état")
	}
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	f.press("g", "left") // nova-prod replié : la recherche doit quand même trouver ses hôtes
	f.press("/")
	f.typeText("nova-prod2")
	if got := visible(f.m); strings.Join(got, ",") != "c:nova-prod,h:ssh-nova-prod2" {
		t.Fatalf("recherche nova-prod2 → %v", got)
	}
	if f.selected() != "h:ssh-nova-prod2" {
		t.Fatalf("la sélection doit sauter au résultat, eu %s", f.selected())
	}

	f.press("ctrl+u")
	f.typeText("#recette")
	if got := visible(f.m); strings.Join(got, ",") != "c:nova-rec,h:ssh-nova-rec1,h:ssh-nova-rec2" {
		t.Fatalf("#recette → %v", got)
	}
	f.press("ctrl+u")
	f.typeText("@example")
	if got := visible(f.m); strings.Join(got, ",") != "c:sans cluster,h:vm-ops-prod,h:ssh-static" {
		t.Fatalf("@example → %v", got)
	}
	f.press("ctrl+u")
	f.typeText("10.200.1.210")
	if f.selected() != "h:ssh-nova-rec2" {
		t.Fatalf("recherche par IP → %s", f.selected())
	}

	f.press("ctrl+u")
	f.typeText("zzz")
	if len(f.m.rows) != 0 || !strings.Contains(f.screen(), "Rien ne correspond") {
		t.Fatal("une recherche sans résultat doit le dire")
	}
	f.press("backspace", "backspace", "backspace")
	f.typeText("nova-rec")
	f.press("down")
	if f.selected() != "h:ssh-nova-rec2" {
		t.Fatalf("↓ dans la recherche → %s", f.selected())
	}

	// Esc efface en gardant l'hôte sélectionné, puis un second Esc sort de la recherche.
	f.press("esc")
	if f.m.query != "" || !f.m.searching || f.selected() != "h:ssh-nova-rec2" {
		t.Fatalf("Esc : q=%q searching=%v sel=%s", f.m.query, f.m.searching, f.selected())
	}
	f.press("esc")
	if f.m.searching {
		t.Fatal("le second Esc doit sortir de la recherche")
	}
	// Hors recherche, les lettres sont des commandes, pas du texte.
	f.press("j")
	if f.m.query != "" {
		t.Fatal("j ne doit pas s'écrire dans la recherche")
	}
}

func TestConnect(t *testing.T) {
	f := newFixture(t)
	f.press("/")
	f.typeText("nova-rec1")
	cmd := f.press("enter")
	if cmd == nil {
		t.Fatal("⏎ sur un hôte doit lancer ssh")
	}
	if strings.Join(f.ran, ",") != "ssh-nova-rec1" {
		t.Fatalf("ssh lancé sur %v", f.ran)
	}
	if f.m.query != "" || f.m.searching || f.selected() != "h:ssh-nova-rec1" {
		t.Fatal("après connexion : recherche effacée, hôte toujours sélectionné")
	}

	// Retour de ssh : connexion normale (même avec un code ≠ 0 du shell distant).
	f.m.Update(sshDoneMsg{alias: "ssh-nova-rec1", err: exitErr(t, 1)})
	if seen, ok := f.m.st.Seen("ssh-nova-rec1"); !ok || !seen.Equal(now) {
		t.Fatal("la dernière connexion doit être enregistrée")
	}
	if !strings.Contains(f.m.toast, "fermée") {
		t.Fatalf("toast = %q", f.m.toast)
	}
	// Échec de ssh (255) : pas de « dernière connexion ».
	f.m.Update(sshDoneMsg{alias: "ssh-nova-rec2", err: exitErr(t, 255)})
	if _, ok := f.m.st.Seen("ssh-nova-rec2"); ok || !strings.Contains(f.m.toast, "échoué") {
		t.Fatalf("échec ssh mal traité : toast=%q", f.m.toast)
	}
}

func exitErr(t *testing.T, code int) error {
	t.Helper()
	err := exec.Command("sh", "-c", "exit "+strconv.Itoa(code)).Run()
	if err == nil {
		t.Fatal("code de sortie attendu")
	}
	return err
}

func TestCopyAndHelp(t *testing.T) {
	f := newFixture(t)
	f.press("y")
	if strings.Join(f.copied, ",") != "ssh ssh-nova-prod1" || !strings.Contains(f.m.toast, "Copié") {
		t.Fatalf("copie : %v %q", f.copied, f.m.toast)
	}
	f.press("g", "y")
	if len(f.copied) != 1 {
		t.Fatal("y sur un cluster ne copie rien")
	}
	f.press("?")
	if !strings.Contains(f.screen(), "Raccourcis clavier") {
		t.Fatal("? doit afficher l'aide")
	}
	f.press("j")
	if f.selected() != "c:nova-prod" {
		t.Fatal("les touches de navigation sont ignorées pendant l'aide")
	}
	f.press("esc")
	if f.m.help {
		t.Fatal("Esc ferme l'aide")
	}
}

func TestRender(t *testing.T) {
	f := newFixture(t)
	s := f.screen()
	for _, want := range []string{
		"◆ hop", "7 hôtes · 2 clusters",
		"▾ nova-prod · 2 hôtes", "ssh-nova-prod1", "10.200.0.193", "p pour pinger",
		"▾ nova-rec · 2 hôtes  #recette", "sans cluster · 3 hôtes", "Tous 7", "Joignables 0",
		"ec2-user@10.200.0.193:22 · vu il y a 3 h", "pas encore pingé · p",
		"Conteneurs Docker (?)", "non listé · r", "connecter", "chercher : hôte, cluster",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("écran sans %q", want)
		}
	}
	lines := strings.Split(s, "\n")
	if len(lines) != 30 {
		t.Errorf("%d lignes, attendu 30 (hauteur du terminal)", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > 110 {
			t.Errorf("ligne %d trop large (%d) : %q", i, w, l)
		}
	}

	// Terminal étroit : le cadre reste intact (aucune ligne repliée).
	for _, size := range [][2]int{{80, 24}, {60, 12}} {
		f.m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, sel := range []string{"g", "j"} {
			f.press(sel)
			lines := strings.Split(f.screen(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%dx%d : %d lignes\n%s", size[0], size[1], len(lines), f.screen())
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Errorf("%dx%d : ligne %d trop large (%d)", size[0], size[1], i, w)
				}
			}
		}
	}
	f.m.Update(tea.WindowSizeMsg{Width: 110, Height: 30})

	f.press("g")
	if s := f.screen(); !strings.Contains(s, "10.200.0.193 → 10.200.0.194") || !strings.Contains(s, "Nœuds (2)") {
		t.Errorf("détail du cluster incomplet :\n%s", s)
	}
	if testing.Verbose() {
		t.Log("\n" + f.screen())
	}
}

func TestScroll(t *testing.T) {
	f := newFixture(t)
	f.m.Update(tea.WindowSizeMsg{Width: 80, Height: 12}) // 5 lignes visibles
	f.press("G")
	if f.m.offset != len(f.m.rows)-f.m.listHeight() {
		t.Fatalf("offset = %d après G", f.m.offset)
	}
	if !strings.Contains(f.screen(), "github.com") {
		t.Fatal("la dernière ligne doit être visible")
	}
	f.press("g")
	if f.m.offset != 0 {
		t.Fatalf("offset = %d après g", f.m.offset)
	}
}
