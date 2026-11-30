package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = Main(args, "v9.9.9", &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionAndHelp(t *testing.T) {
	for _, a := range []string{"--version", "-v", "version"} {
		if code, out, _ := run(a); code != 0 || out != "hop v9.9.9\n" {
			t.Errorf("%s → %d %q", a, code, out)
		}
	}
	if code, out, _ := run("--help"); code != 0 || !strings.HasPrefix(out, "usage : hop") {
		t.Errorf("--help → %d %q", code, out)
	}
	if code, _, errOut := run("inconnu"); code != 2 || !strings.HasPrefix(errOut, "usage : hop") {
		t.Errorf("commande inconnue → %d %q", code, errOut)
	}
}

func TestCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	conf := "Host ssh-nova-prod1\n    HostName 10.200.0.193\n    User ec2-user\n\nHost ssh-nova-prod2\n    HostName 10.200.0.194\n\n# hop: tags=outils\nHost box\n    HostName 10.0.0.1\n    IdentityFile ~/.ssh/k\n"
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run("check", path)
	if code != 0 || errOut != "" {
		t.Fatalf("check → %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"(3 blocs) : aller-retour identique", "nova-prod     ssh-nova-prod1  10.200.0.193  ec2-user", "sans cluster  box", "~/.ssh/k"} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie sans %q :\n%s", want, out)
		}
	}
	// check n'écrit rien.
	if data, _ := os.ReadFile(path); string(data) != conf {
		t.Fatal("check ne doit pas modifier la configuration")
	}
	if code, _, errOut := run("check", filepath.Join(t.TempDir(), "absent", "x")); code != 0 {
		t.Errorf("config absente → %d %q (une config vide est valide)", code, errOut)
	}
}

func TestEnvPaths(t *testing.T) {
	e := Env{StateDir: "/s"}
	if e.backupDir() != "/s/backups" || e.controlDir() != "/s/cm" || e.tmuxConf() != "/s/tmux.conf" {
		t.Error("chemins du répertoire d'état")
	}
}
