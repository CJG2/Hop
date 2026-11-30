package remote

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSSH écrit un faux binaire ssh : il note ses arguments et imite le serveur selon
// le contenu de $dir/mode.
//   - « -O check » : réussit si $dir/master existe ;
//   - « -f -N »    : crée $dir/master (sauf mode « down ») ;
//   - commande     : renvoie $dir/out sur stdout, avec le code $dir/code.
func fakeSSH(t *testing.T) (*Runner, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "ssh")
	sh := `#!/bin/sh
d="` + dir + `"
printf '%s\n' "$*" | tr '\n' ' ' >> "$d/calls"; echo >> "$d/calls"
case "$*" in
  *"-O check"*) [ -f "$d/master" ] && exit 0; exit 255 ;;
  *" -N "*)
    if [ "$(cat "$d/mode" 2>/dev/null)" = down ]; then
      echo "ssh: connect to host 10.88.7.80 port 22: Operation timed out" >&2; exit 255
    fi
    touch "$d/master"; exit 0 ;;
esac
cat "$d/out" 2>/dev/null
exit "$(cat "$d/code" 2>/dev/null || echo 0)"
`
	if err := os.WriteFile(bin, []byte(sh), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runner{SSH: bin, ControlDir: filepath.Join(dir, "cm"), Timeout: 5 * time.Second, Persist: "10m"}
	return r, dir
}

func set(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func calls(t *testing.T, dir string) []string {
	data, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

const psLine = `{"ID":"4ea741eb6d65","Image":"reg/order-service-back-web:1.92.0","Names":"ecs-order-service-back-recette-196-web-98bacf91f98fff903c00","Status":"Up 6 hours","Ports":""}`

func TestDockerPSSudo(t *testing.T) {
	r, dir := fakeSSH(t)
	set(t, dir, "out", "HOP_DOCKER=sudo\n"+psLine+"\n")
	snap, err := r.DockerPS(context.Background(), "ssh-nova-rec1")
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Sudo || len(snap.Containers) != 1 || snap.Containers[0].Label() != "order-service-back/web" {
		t.Fatalf("snapshot = %+v", snap)
	}
	c := calls(t, dir)
	if len(c) != 3 || !strings.Contains(c[0], "-O check") || !strings.Contains(c[1], "ControlMaster=yes") ||
		!strings.Contains(c[1], "BatchMode=yes") || !strings.Contains(c[2], "ControlMaster=no") {
		t.Fatalf("appels ssh = %q", c)
	}
	// Second appel : la connexion maître existe, on ne la relance pas.
	if _, err := r.DockerPS(context.Background(), "ssh-nova-rec1"); err != nil {
		t.Fatal(err)
	}
	if c := calls(t, dir); len(c) != 5 || strings.Contains(c[4], " -N ") {
		t.Fatalf("la connexion maître doit être réutilisée : %q", c)
	}
}

func TestScriptAvoidsFullJSON(t *testing.T) {
	if strings.Contains(script, "{{json .}}") {
		t.Fatal("« {{json .}} » calcule la taille des conteneurs : ~35 s sur un nœud ECS")
	}
	if strings.Count(script, psFormat) != 2 {
		t.Fatal("le format minimal doit servir pour docker et pour sudo docker")
	}
}

func TestDockerPSDirectAndUnavailable(t *testing.T) {
	r, dir := fakeSSH(t)
	for _, tc := range []struct{ out, code, unavailable string }{
		{"HOP_DOCKER=direct\n" + psLine + "\n", "0", ""},
		{"HOP_NODOCKER\n", "0", NoDocker},
		{"HOP_DENIED\n", "0", Denied},
		{"", "1", NoShell}, // GitHub : « Invalid command », code 1
	} {
		set(t, dir, "out", tc.out)
		set(t, dir, "code", tc.code)
		snap, err := r.DockerPS(context.Background(), "h")
		if err != nil {
			t.Fatalf("%q : %v", tc.out, err)
		}
		if snap.Unavailable != tc.unavailable || snap.Sudo {
			t.Errorf("%q → %+v", tc.out, snap)
		}
		c := calls(t, dir)
		if closed := strings.Contains(c[len(c)-1], "-O exit"); closed != (tc.unavailable != "") {
			t.Errorf("%q : connexion maître fermée = %v", tc.out, closed)
		}
	}
}

func TestDockerPSConnectionError(t *testing.T) {
	r, dir := fakeSSH(t)
	set(t, dir, "mode", "down")
	_, err := r.DockerPS(context.Background(), "VM-OPS-PROD")
	if err == nil || !strings.Contains(err.Error(), "Operation timed out") {
		t.Fatalf("erreur = %v", err)
	}
}

func TestDockerPSBadJSON(t *testing.T) {
	r, dir := fakeSSH(t)
	set(t, dir, "out", "HOP_DOCKER=direct\n{cassé\n")
	if _, err := r.DockerPS(context.Background(), "h"); err == nil {
		t.Fatal("un JSON invalide doit être une erreur")
	}
}

func TestInteractiveArgs(t *testing.T) {
	r := &Runner{SSH: "ssh", ControlDir: "/cm"}
	got := strings.Join(r.Exec("ssh-nova-rec1", true, "4ea741eb6d65"), " ")
	want := `-t -o ControlPath=/cm/%C -o ControlMaster=no -- ssh-nova-rec1 sudo docker exec -it 4ea741eb6d65 sh -c 'if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi'`
	if got != want {
		t.Errorf("Exec =\n%s\nattendu\n%s", got, want)
	}
	if got := strings.Join(r.Logs("h", false, "abc"), " "); got != "-t -o ControlPath=/cm/%C -o ControlMaster=no -- h docker logs -f --tail 200 abc" {
		t.Errorf("Logs = %s", got)
	}
	if got := strings.Join(r.Session("h"), " "); got != "-o ControlPath=/cm/%C -o ControlMaster=no -- h" {
		t.Errorf("Session = %s", got)
	}
	if got := ExecLine("ssh-nova-rec1", true, "abc"); got != "ssh -t ssh-nova-rec1 sudo docker exec -it abc sh" {
		t.Errorf("ExecLine = %s", got)
	}
}

func TestNewShortControlDir(t *testing.T) {
	r := New("/Users/quelquun/" + strings.Repeat("x", 80) + "/cm")
	if len(r.ControlDir)+41 > 100 {
		t.Fatalf("chemin de socket trop long : %s", r.ControlDir)
	}
}
