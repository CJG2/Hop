package manage

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
)

const base = `Host VM-OPS-PROD
    HostName 10.88.7.80
    User example
    IdentityFile ~/.ssh/id_rsa_usb

Host ssh-nova-prod1
    HostName 10.200.0.193
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_prod

Host ssh-nova-prod2
    HostName 10.200.0.194
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_prod

Host ssh-nova-rec1
    HostName 10.200.1.209
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_recette

Host ssh-nova-rec2
    HostName 10.200.1.210
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_recette

# GitHub perso (clé par défaut)
Host github.com
    HostName github.com
    User git
`

type env struct {
	m       *Manager
	path    string
	backups string
}

func open(t *testing.T) *env {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".ssh", "config")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(home, "backups")
	m, err := Open(path, sshconfig.Options{Home: home}, backups, "carlos")
	if err != nil {
		t.Fatal(err)
	}
	return &env{m: m, path: path, backups: backups}
}

func (e *env) file(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(e.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tree résume l'inventaire relu depuis le disque : « nova-prod: a b | nova-rec: c | sans cluster: d ».
func (e *env) tree(t *testing.T) string {
	t.Helper()
	cfg, err := sshconfig.Load(e.path, sshconfig.Options{Home: filepath.Dir(filepath.Dir(e.path))})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, c := range inventory.Build(cfg.Hosts(), "carlos").Clusters {
		var names []string
		for _, h := range c.Hosts {
			names = append(names, h.Alias)
		}
		parts = append(parts, c.Name+": "+strings.Join(names, " "))
	}
	return strings.Join(parts, " | ")
}

func (e *env) backupsCount() int {
	entries, _ := os.ReadDir(e.backups)
	return len(entries)
}

func TestAddHostInCluster(t *testing.T) {
	e := open(t)
	err := e.m.AddHost(HostSpec{Alias: "ssh-nova-prod3", HostName: "10.200.0.195", User: "ec2-user", Port: "22",
		IdentityFile: "~/.ssh/id_rsa_prod", Cluster: "nova-prod"})
	if err != nil {
		t.Fatal(err)
	}
	got := e.file(t)
	want := strings.Replace(base, `Host ssh-nova-rec1`, `Host ssh-nova-prod3
    HostName 10.200.0.195
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_prod

Host ssh-nova-rec1`, 1)
	if got != want {
		t.Fatalf("fichier =\n%s", got)
	}
	if e.backupsCount() != 1 {
		t.Error("une sauvegarde doit précéder l'écriture")
	}
	if e.tree(t) != "nova-prod: ssh-nova-prod1 ssh-nova-prod2 ssh-nova-prod3 | nova-rec: ssh-nova-rec1 ssh-nova-rec2 | sans cluster: VM-OPS-PROD github.com" {
		t.Errorf("arbre = %s", e.tree(t))
	}
}

func TestAddHostExplicitCluster(t *testing.T) {
	e := open(t)
	// Le nom ne permet pas la déduction : « # hop: cluster=nova-rec » est écrit.
	if err := e.m.AddHost(HostSpec{Alias: "bastion-rec", HostName: "10.200.1.5", User: "admin", Cluster: "nova-rec", Tags: []string{"bastion"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.file(t), "    IdentityFile ~/.ssh/id_rsa_recette\n\n# hop: cluster=nova-rec tags=bastion\nHost bastion-rec\n    HostName 10.200.1.5\n    User admin\n\n# GitHub") {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if !strings.Contains(e.tree(t), "nova-rec: ssh-nova-rec1 ssh-nova-rec2 bastion-rec") {
		t.Errorf("arbre = %s", e.tree(t))
	}
	// Sans cluster : à la fin du fichier.
	if err := e.m.AddHost(HostSpec{Alias: "ssh-ex-n8n", HostName: "10.5.7.66", User: "example", Port: "2222"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(e.file(t), "    User git\n\nHost ssh-ex-n8n\n    HostName 10.5.7.66\n    User example\n    Port 2222\n") {
		t.Fatalf("fin du fichier =\n%s", e.file(t))
	}
}

func TestAddHostErrors(t *testing.T) {
	e := open(t)
	for _, s := range []HostSpec{
		{Alias: "", HostName: "1.2.3.4"},
		{Alias: "a b", HostName: "1.2.3.4"},
		{Alias: "x", HostName: ""},
		{Alias: "x", HostName: "1.2.3.4", Port: "abc"},
		{Alias: "x", HostName: "1.2.3.4", Port: "70000"},
		{Alias: "SSH-NOVA-PROD1", HostName: "1.2.3.4"},
		{Alias: "x", HostName: "1.2.3.4", Cluster: "inconnu"},
	} {
		if err := e.m.AddHost(s); err == nil {
			t.Errorf("%+v devrait être refusé", s)
		}
	}
	if e.file(t) != base || e.backupsCount() != 0 {
		t.Fatal("une opération refusée ne doit rien écrire")
	}
}

func TestEditHost(t *testing.T) {
	e := open(t)
	// Seul le port change : une seule ligne ajoutée, rien d'autre ne bouge.
	err := e.m.EditHost("ssh-nova-rec1", HostSpec{Alias: "ssh-nova-rec1", HostName: "10.200.1.209", User: "ec2-user",
		Port: "2200", IdentityFile: "~/.ssh/id_rsa_recette", Cluster: "nova-rec"})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.file(t); got != strings.Replace(base, "id_rsa_recette\n\nHost ssh-nova-rec2", "id_rsa_recette\n    Port 2200\n\nHost ssh-nova-rec2", 1) {
		t.Fatalf("fichier =\n%s", got)
	}

	// Renommage + déplacement vers nova-prod : ssh-nova-rec1 reste dans nova-rec (épinglé), même seul.
	err = e.m.EditHost("ssh-nova-rec2", HostSpec{Alias: "ssh-nova-prod9", HostName: "10.200.0.199", User: "ec2-user",
		IdentityFile: "~/.ssh/id_rsa_prod", Cluster: "nova-prod", Tags: []string{"neuf"}})
	if err != nil {
		t.Fatal(err)
	}
	if e.tree(t) != "nova-prod: ssh-nova-prod1 ssh-nova-prod2 ssh-nova-prod9 | nova-rec: ssh-nova-rec1 | sans cluster: VM-OPS-PROD github.com" {
		t.Errorf("arbre = %s", e.tree(t))
	}
	f := e.file(t)
	if !strings.Contains(f, "# hop: cluster=nova-rec\nHost ssh-nova-rec1") {
		t.Errorf("ssh-nova-rec1 doit être épinglé dans nova-rec :\n%s", f)
	}
	if !strings.Contains(f, "# hop: tags=neuf\nHost ssh-nova-prod9\n    HostName 10.200.0.199\n    User ec2-user\n    IdentityFile ~/.ssh/id_rsa_prod\n") {
		t.Errorf("ssh-nova-prod9 mal écrit (déduit de son nom, pas besoin de cluster=) :\n%s", f)
	}

	// User absent de la config et égal à l'utilisateur local : on ne l'ajoute pas.
	if err := e.m.AddHost(HostSpec{Alias: "box", HostName: "10.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	if err := e.m.EditHost("box", HostSpec{Alias: "box", HostName: "10.0.0.2", User: "carlos", Port: "22"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(e.file(t), "Host box\n    HostName 10.0.0.2\n") {
		t.Errorf("fin =\n%s", e.file(t))
	}
}

func TestEditHostToSolo(t *testing.T) {
	e := open(t)
	if err := e.m.AddHost(HostSpec{Alias: "ssh-nova-prod3", HostName: "10.200.0.195", Cluster: "nova-prod"}); err != nil {
		t.Fatal(err)
	}
	// Sortir ssh-nova-prod3 du cluster : son nom le rangerait dans nova-prod, il faut cluster=-.
	if err := e.m.EditHost("ssh-nova-prod3", HostSpec{Alias: "ssh-nova-prod3", HostName: "10.200.0.195", User: "carlos"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.file(t), "# hop: cluster=-\nHost ssh-nova-prod3") {
		t.Fatalf("fichier =\n%s", e.file(t))
	}
	if !strings.Contains(e.tree(t), "sans cluster: VM-OPS-PROD ssh-nova-prod3 github.com") {
		t.Errorf("arbre = %s", e.tree(t))
	}
	// Et le remettre : le commentaire disparaît.
	if err := e.m.EditHost("ssh-nova-prod3", HostSpec{Alias: "ssh-nova-prod3", HostName: "10.200.0.195", User: "carlos", Cluster: "nova-prod"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.file(t), "# hop:") {
		t.Fatalf("le commentaire hop doit disparaître :\n%s", e.file(t))
	}
}

func TestDeleteHostKeepsCluster(t *testing.T) {
	e := open(t)
	if err := e.m.DeleteHost("ssh-nova-rec2"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.file(t), "ssh-nova-rec2") {
		t.Fatal("ssh-nova-rec2 doit être supprimé")
	}
	if !strings.Contains(e.tree(t), "nova-rec: ssh-nova-rec1 |") {
		t.Errorf("le dernier nœud reste dans son cluster : %s", e.tree(t))
	}
}

func TestAddCluster(t *testing.T) {
	e := open(t)
	ips, err := ParseRange("10.200.2.10-12")
	if err != nil {
		t.Fatal(err)
	}
	aliases, err := e.m.AddCluster("clstaging", []string{"staging"}, ips, "ec2-user", "22", "~/.ssh/id_rsa_recette")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(aliases, " ") != "ssh-clstaging1 ssh-clstaging2 ssh-clstaging3" {
		t.Fatalf("alias = %v", aliases)
	}
	want := base + `
# hop: tags=staging
Host ssh-clstaging1
    HostName 10.200.2.10
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_recette

# hop: tags=staging
Host ssh-clstaging2
    HostName 10.200.2.11
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_recette

# hop: tags=staging
Host ssh-clstaging3
    HostName 10.200.2.12
    User ec2-user
    IdentityFile ~/.ssh/id_rsa_recette
`
	if got := e.file(t); got != want {
		t.Fatalf("fichier =\n%s", got)
	}
	if !strings.Contains(e.tree(t), "clstaging: ssh-clstaging1 ssh-clstaging2 ssh-clstaging3") {
		t.Errorf("arbre = %s", e.tree(t))
	}

	// Un seul nœud : la déduction ne suffit pas, cluster= est écrit.
	if _, err := e.m.AddCluster("solo1", nil, []string{"10.9.9.9"}, "root", "", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.file(t), "# hop: cluster=solo1\nHost ssh-solo11\n") {
		t.Fatalf("fichier =\n%s", e.file(t))
	}

	for _, tc := range []struct {
		name string
		ips  []string
	}{{"nova-prod", []string{"1.1.1.1"}}, {"vide", nil}, {"a b", []string{"1.1.1.1"}}, {"sans cluster", []string{"1.1.1.1"}}} {
		if _, err := e.m.AddCluster(tc.name, nil, tc.ips, "", "", ""); err == nil {
			t.Errorf("AddCluster(%q) devrait être refusé", tc.name)
		}
	}
}

func TestEditCluster(t *testing.T) {
	e := open(t)
	if err := e.m.EditCluster("nova-prod", "production", []string{"prod", "critique"}); err != nil {
		t.Fatal(err)
	}
	f := e.file(t)
	for _, h := range []string{"ssh-nova-prod1", "ssh-nova-prod2"} {
		if !strings.Contains(f, "# hop: cluster=production tags=prod,critique\nHost "+h+"\n") {
			t.Errorf("%s : commentaire attendu\n%s", h, f)
		}
	}
	if !strings.Contains(e.tree(t), "production: ssh-nova-prod1 ssh-nova-prod2") {
		t.Errorf("arbre = %s", e.tree(t))
	}
	// Changer les tags remplace ceux du cluster, garde ceux propres à l'hôte.
	if err := e.m.EditHost("ssh-nova-prod1", HostSpec{Alias: "ssh-nova-prod1", HostName: "10.200.0.193", User: "ec2-user",
		IdentityFile: "~/.ssh/id_rsa_prod", Cluster: "production", Tags: []string{"prod", "critique", "web"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.m.EditCluster("production", "production", []string{"prod"}); err != nil {
		t.Fatal(err)
	}
	cfg := e.m.Config()
	h1, _ := cfg.Find("ssh-nova-prod1")
	h2, _ := cfg.Find("ssh-nova-prod2")
	if !reflect.DeepEqual(h1.Meta.Tags, []string{"web", "prod"}) || !reflect.DeepEqual(h2.Meta.Tags, []string{"prod"}) {
		t.Errorf("tags : %v / %v", h1.Meta.Tags, h2.Meta.Tags)
	}
	if err := e.m.EditCluster("production", "nova-rec", nil); err == nil {
		t.Error("renommer vers un cluster existant doit être refusé")
	}
	if err := e.m.EditCluster(inventory.SoloName, "x", nil); err == nil {
		t.Error("« sans cluster » n'est pas modifiable")
	}
}

func TestDeleteCluster(t *testing.T) {
	e := open(t)
	if err := e.m.DeleteCluster("nova-rec", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.tree(t), "sans cluster: VM-OPS-PROD ssh-nova-rec1 ssh-nova-rec2 github.com") {
		t.Errorf("k : les hôtes vont dans « sans cluster » : %s", e.tree(t))
	}
	if strings.Count(e.file(t), "# hop: cluster=-") != 2 {
		t.Errorf("fichier =\n%s", e.file(t))
	}
	if err := e.m.DeleteCluster("nova-prod", false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.file(t), "nova-prod") {
		t.Errorf("nova-prod et ses hôtes doivent disparaître :\n%s", e.file(t))
	}
}

func TestChangedOnDiskRollsBack(t *testing.T) {
	e := open(t)
	// Quelqu'un modifie le fichier entre-temps : Hop refuse et relit.
	modified := base + "\nHost ajoute-ailleurs\n    HostName 1.1.1.1\n"
	if err := os.WriteFile(e.path, []byte(modified), 0o600); err != nil {
		t.Fatal(err)
	}
	err := e.m.AddHost(HostSpec{Alias: "x", HostName: "2.2.2.2"})
	if !errors.Is(err, sshconfig.ErrChangedOnDisk) {
		t.Fatalf("erreur = %v", err)
	}
	if e.file(t) != modified {
		t.Fatal("le fichier modifié ailleurs ne doit pas être écrasé")
	}
	if _, ok := e.m.Config().Find("ajoute-ailleurs"); !ok {
		t.Fatal("après refus, Hop doit avoir relu le fichier")
	}
	if err := e.m.AddHost(HostSpec{Alias: "x", HostName: "2.2.2.2"}); err != nil {
		t.Fatalf("après relecture, l'ajout doit passer : %v", err)
	}
}

func TestSharedBlockRollsBack(t *testing.T) {
	e := open(t)
	if err := os.WriteFile(e.path, []byte(base+"\nHost web1 web2\n    User www\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Reload(); err != nil {
		t.Fatal(err)
	}
	before := e.file(t)
	err := e.m.EditHost("web1", HostSpec{Alias: "web1", HostName: "1.1.1.1", User: "www"})
	if !errors.Is(err, sshconfig.ErrSharedBlock) {
		t.Fatalf("erreur = %v", err)
	}
	if e.file(t) != before || e.m.Config().Files[0].Dirty() {
		t.Fatal("rien ne doit être écrit ni rester modifié en mémoire")
	}
}
