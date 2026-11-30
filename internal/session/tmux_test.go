package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realTmux démarre un serveur tmux isolé (socket propre au test) avec la configuration de Hop.
func realTmux(t *testing.T) (*Tmux, string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux absent")
	}
	tm := &Tmux{Bin: "tmux", Socket: fmt.Sprintf("hoptest-%d-%d", os.Getpid(), time.Now().UnixNano()%100000)}
	conf := filepath.Join(t.TempDir(), "tmux.conf")
	if err := WriteConfig(conf, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tm.cmd("kill-server").Run() })
	return tm, conf
}

func (t *Tmux) mustRun(tb testing.TB, args ...string) string {
	tb.Helper()
	out, err := t.run(args...)
	if err != nil {
		tb.Fatalf("tmux %v : %v", args, err)
	}
	return out
}

func (t *Tmux) current(tb testing.TB) string {
	return t.mustRun(tb, "display-message", "-p", "-t", Name+":", "#{window_index} #{window_name}")
}

func TestConfigIsValid(t *testing.T) {
	tm, conf := realTmux(t)
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")
	// Recharger la configuration ne doit produire aucune erreur.
	if out, err := tm.run("source-file", conf); err != nil || out != "" {
		t.Fatalf("source-file : %q %v", out, err)
	}
	for _, opt := range []string{"prefix", "status-position", "renumber-windows"} {
		t.Logf("%s = %s", opt, tm.mustRun(t, "show-options", "-gv", opt))
	}
	if v := tm.mustRun(t, "show-options", "-gv", "prefix"); v != "None" {
		t.Errorf("pas de préfixe attendu, eu %q", v)
	}
	keys := tm.mustRun(t, "list-keys", "-T", "root")
	for _, want := range []string{"C-g", "M-1", "M-9", "M-0"} {
		if !strings.Contains(keys, want) {
			t.Errorf("raccourci %s absent :\n%s", want, keys)
		}
	}
}

func TestOpenSelectCountLastKill(t *testing.T) {
	tm, conf := realTmux(t)
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")

	if err := tm.Open("host:ssh-nova-rec1", "host", "ssh-nova-rec1", []string{"sleep", "300"}); err != nil {
		t.Fatal(err)
	}
	if got := tm.current(t); got != "1 ssh-nova-rec1" {
		t.Fatalf("fenêtre courante = %q", got)
	}
	if err := tm.Open("exec:ssh-nova-rec1:abc", "exec", "nova-rec1 › iam-v2/web", []string{"sleep", "300"}); err != nil {
		t.Fatal(err)
	}
	if tm.Count() != 2 || tm.current(t) != "2 nova-rec1 › iam-v2/web" {
		t.Fatalf("count=%d courant=%q", tm.Count(), tm.current(t))
	}
	// Même clé : on revient sur la fenêtre existante, sans en créer.
	if err := tm.Open("host:ssh-nova-rec1", "host", "ignoré", []string{"sleep", "300"}); err != nil {
		t.Fatal(err)
	}
	if tm.Count() != 2 || tm.current(t) != "1 ssh-nova-rec1" {
		t.Fatalf("réutilisation : count=%d courant=%q", tm.Count(), tm.current(t))
	}
	if err := tm.Last(); err != nil || tm.current(t) != "2 nova-rec1 › iam-v2/web" {
		t.Fatalf("Last : %v, courant=%q", err, tm.current(t))
	}

	// Une session qui se termine ferme son onglet ; les suivants sont renumérotés.
	tm.mustRun(t, "kill-window", "-t", Name+":1")
	if tm.Count() != 1 || !strings.HasPrefix(tm.mustRun(t, "list-windows", "-t", Name+":", "-F", "#{window_index} #{window_name}"), "0 hop\n1 nova-rec1") {
		t.Fatalf("renumérotation : %s", tm.mustRun(t, "list-windows", "-t", Name+":", "-F", "#{window_index} #{window_name}"))
	}

	if err := tm.KillAll(); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.run("has-session", "-t", Name); err == nil {
		t.Fatal("KillAll doit arrêter le serveur")
	}
}

func TestWrapReturnsToList(t *testing.T) {
	tm, conf := realTmux(t)
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")
	// Le script de session revient à la liste quand son onglet est affiché. On remplace
	// ssh par « true » et le socket par celui du test.
	argv := Wrap(nil, true)
	argv[2] = strings.ReplaceAll(strings.Replace(argv[2], `ssh "$@"`, "true", 1), "-L "+Socket, "-L "+tm.Socket)
	if err := tm.Open("host:x", "host", "x", argv); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for tm.Count() > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if tm.Count() != 0 || tm.current(t) != "0 hop" {
		t.Fatalf("après la fin de la session : count=%d courant=%q", tm.Count(), tm.current(t))
	}
}

func TestLaunchArgs(t *testing.T) {
	tm, conf := realTmux(t)
	args, err := tm.LaunchArgs(conf, "/usr/local/bin/hop")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(args, " "); !strings.Contains(got, "new-session -s hop -n hop -e HOP_INNER=1") || !strings.HasSuffix(got, "-- /usr/local/bin/hop") {
		t.Fatalf("premier lancement : %s", got)
	}

	// Faux binaire hop qui reste en vie, comme la vraie liste.
	fakeHop := filepath.Join(t.TempDir(), "hop")
	if err := os.WriteFile(fakeHop, []byte("#!/bin/sh\nsleep 300\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Serveur existant (le terminal a été fermé) : on rejoint la session.
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")
	if err := tm.Open("host:a", "host", "a", []string{"sleep", "300"}); err != nil {
		t.Fatal(err)
	}
	args, err = tm.LaunchArgs(conf, fakeHop)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(args[1:], " "); got != "-L "+tm.Socket+" attach-session -t hop:hop" {
		t.Fatalf("relance : %s", got)
	}

	// La fenêtre de la liste a disparu : elle est recréée en première position.
	tm.mustRun(t, "kill-window", "-t", Name+":=hop")
	if _, err := tm.LaunchArgs(conf, fakeHop); err != nil {
		t.Fatal(err)
	}
	if got := tm.mustRun(t, "list-windows", "-t", Name+":", "-F", "#{window_index} #{window_name}"); !strings.HasPrefix(got, "0 hop\n1 a") {
		t.Fatalf("fenêtres = %q", got)
	}
}

func TestWithoutTMUX(t *testing.T) {
	got := withoutTMUX([]string{"A=1", "TMUX=/tmp/x,1,0", "TMUX_PANE=%1", "B=2"})
	if strings.Join(got, " ") != "A=1 B=2" {
		t.Fatalf("env = %v", got)
	}
}

func TestStatusBarOnlyWithSessions(t *testing.T) {
	tm, conf := realTmux(t)
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")
	status := func() string { return tm.mustRun(t, "display-message", "-p", "-t", Name+":", "#{status}") }
	if s := status(); s != "off" {
		t.Fatalf("sans session, pas de barre d'onglets : %q", s)
	}
	if err := tm.Open("host:a", "host", "ssh-nova-rec1", []string{"sleep", "300"}); err != nil {
		t.Fatal(err)
	}
	if s := status(); s != "on" {
		t.Fatalf("avec une session, la barre apparaît : %q", s)
	}
	if icon := tm.mustRun(t, "display-message", "-p", "-t", Name+":1", "#{@hop_icon} #{@hop_icolor}"); icon != "● #4ade80" {
		t.Errorf("icône de l'onglet = %q", icon)
	}
	tabs := tm.mustRun(t, "display-message", "-p", "-t", Name+":1", "#{E:window-status-current-format}")
	if !strings.Contains(tabs, "1 #[fg=#4ade80]●") || !strings.Contains(tabs, "ssh-nova-rec1") {
		t.Errorf("format d'onglet = %q", tabs)
	}
	tm.mustRun(t, "kill-window", "-t", Name+":1")
	if s := status(); s != "off" {
		t.Fatalf("la barre disparaît avec la dernière session : %q", s)
	}
}

func TestTrueColor(t *testing.T) {
	for _, tc := range []struct {
		env  []string
		want bool
	}{
		{[]string{"COLORTERM=truecolor"}, true},
		{[]string{"TERM_PROGRAM=ghostty"}, true},
		{[]string{"TERM=xterm-kitty"}, true},
		{[]string{"TERM_PROGRAM=Apple_Terminal", "TERM=xterm-256color"}, false},
	} {
		if got := TrueColor(tc.env); got != tc.want {
			t.Errorf("TrueColor(%v) = %v", tc.env, got)
		}
	}
	if !strings.Contains(Config(true), ",*:RGB") || strings.Contains(Config(false), "RGB") {
		t.Error("RGB seulement si le terminal l'affiche")
	}
}

func TestSelect(t *testing.T) {
	tm, conf := realTmux(t)
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-s", Name, "-n", Name, "--", "sleep", "300")
	for _, k := range []string{"a", "b"} {
		if err := tm.Open("host:"+k, "host", k, []string{"sleep", "300"}); err != nil {
			t.Fatal(err)
		}
	}
	tm.mustRun(t, "select-window", "-t", Name+":=hop")
	if err := tm.Select(2); err != nil || tm.current(t) != "2 b" {
		t.Fatalf("Select(2) : %v, courant=%q", err, tm.current(t))
	}
	if err := tm.Select(1); err != nil || tm.current(t) != "1 a" {
		t.Fatalf("Select(1) : %v, courant=%q", err, tm.current(t))
	}
	if err := tm.Select(5); err == nil || err.Error() != "pas d’onglet 5" {
		t.Fatalf("onglet inexistant : %v", err)
	}
}

// TestCtrlGKeepsNextKey envoie de vraies frappes à un client attaché (send-keys -K) :
// elles passent par les raccourcis, comme au clavier. Après Ctrl+G, la touche suivante
// doit arriver à la liste (Hop la lit : chiffre = onglet), jamais être avalée.
func TestCtrlGKeepsNextKey(t *testing.T) {
	tm, conf := realTmux(t)
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script absent")
	}
	// La « liste » est ici un simple cat, pour voir ce qu'elle reçoit.
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-x", "100", "-y", "30", "-s", Name, "-n", Name, "--", "cat")
	for _, w := range []string{"a", "b"} {
		if err := tm.Open("host:"+w, "host", w, []string{"cat"}); err != nil {
			t.Fatal(err)
		}
	}
	client := exec.Command("script", "-q", "/dev/null", "tmux", "-L", tm.Socket, "attach-session", "-t", Name)
	client.Env = withoutTMUX(os.Environ())
	stdin, err := client.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); _ = client.Process.Kill(); _ = client.Wait() })
	var name string
	for deadline := time.Now().Add(5 * time.Second); name == "" && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		name, _ = tm.run("list-clients", "-F", "#{client_name}")
	}
	if name == "" {
		t.Fatal("client tmux non attaché")
	}
	keys := func(k ...string) {
		for _, key := range k {
			tm.mustRun(t, "send-keys", "-K", "-c", name, key)
		}
		time.Sleep(150 * time.Millisecond)
	}

	keys("C-g", "é", "2") // depuis la session b : Ctrl+G, puis la touche 2 (sans et avec Maj)
	if got := tm.current(t); got != "0 hop" {
		t.Fatalf("Ctrl+G depuis une session : %q", got)
	}
	if pane := tm.mustRun(t, "capture-pane", "-p", "-t", Name+":0"); !strings.Contains(pane, "é2") {
		t.Fatalf("la liste doit recevoir é et 2 (Hop les lit comme onglet 2) : %q", pane)
	}
	keys("C-g", "l", "s") // vers la dernière session : « ls » arrive entier
	if got := tm.current(t); got != "2 b" {
		t.Fatalf("Ctrl+G depuis la liste : %q", got)
	}
	if pane := tm.mustRun(t, "capture-pane", "-p", "-t", Name+":2"); !strings.Contains(pane, "ls") {
		t.Fatalf("« ls » doit arriver entier dans la session : %q", pane)
	}
}

// TestCtrlDigit : Ctrl+2 va à l'onglet 2, et Échap / Retour arrière (que Ctrl+3 et
// Ctrl+8 imitent sur les terminaux sans touches étendues) arrivent toujours à la session.
func TestCtrlDigit(t *testing.T) {
	tm, conf := realTmux(t)
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script absent")
	}
	tm.mustRun(t, "-f", conf, "new-session", "-d", "-x", "100", "-y", "30", "-s", Name, "-n", Name, "--", "sleep", "300")
	for _, w := range []string{"a", "b"} {
		if err := tm.Open("host:"+w, "host", w, []string{"cat", "-v"}); err != nil {
			t.Fatal(err)
		}
	}
	if v := tm.mustRun(t, "show-options", "-sv", "extended-keys"); v != "on" {
		t.Fatalf("extended-keys = %q", v)
	}
	client := exec.Command("script", "-q", "/dev/null", "tmux", "-L", tm.Socket, "attach-session", "-t", Name)
	client.Env = withoutTMUX(os.Environ())
	stdin, err := client.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); _ = client.Process.Kill(); _ = client.Wait() })
	var name string
	for deadline := time.Now().Add(5 * time.Second); name == "" && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		name, _ = tm.run("list-clients", "-F", "#{client_name}")
	}
	if name == "" {
		t.Fatal("client tmux non attaché")
	}
	keys := func(k ...string) {
		for _, key := range k {
			tm.mustRun(t, "send-keys", "-K", "-c", name, key)
		}
		time.Sleep(150 * time.Millisecond)
	}
	tm.mustRun(t, "select-window", "-t", Name+":=hop")
	keys("C-2")
	if got := tm.current(t); got != "2 b" {
		t.Fatalf("Ctrl+2 : %q", got)
	}
	keys("C-1")
	if got := tm.current(t); got != "1 a" {
		t.Fatalf("Ctrl+1 : %q", got)
	}
	// Ctrl+→ / Ctrl+← : onglet suivant / précédent, en boucle (liste comprise).
	keys("C-Right")
	if got := tm.current(t); got != "2 b" {
		t.Fatalf("Ctrl+→ depuis 1 : %q", got)
	}
	keys("C-Right")
	if got := tm.current(t); got != "0 hop" {
		t.Fatalf("Ctrl+→ depuis le dernier onglet : %q", got)
	}
	keys("C-Left")
	if got := tm.current(t); got != "2 b" {
		t.Fatalf("Ctrl+← depuis la liste : %q", got)
	}
	keys("C-Left")
	if got := tm.current(t); got != "1 a" {
		t.Fatalf("Ctrl+← depuis 2 : %q", got)
	}
	// Les flèches simples restent à la session.
	keys("Left", "Right")
	if got := tm.current(t); got != "1 a" {
		t.Fatalf("les flèches seules ne changent pas d'onglet : %q", got)
	}
	keys("x", "Escape", "y", "Enter")
	if got := tm.current(t); got != "1 a" {
		t.Fatalf("Échap ne doit pas changer d'onglet : %q", got)
	}
	if pane := tm.mustRun(t, "capture-pane", "-p", "-t", Name+":1"); !strings.Contains(pane, "x^[y") {
		t.Fatalf("Échap doit arriver à la session : %q", pane)
	}
}
