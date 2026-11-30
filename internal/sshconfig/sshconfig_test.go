package sshconfig

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "réécrit les fichiers .golden")

func fixtures(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/*.conf")
	if err != nil || len(files) == 0 {
		t.Fatalf("pas de fixtures : %v", err)
	}
	return files
}

func load(t *testing.T, name string) *Config {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return &Config{Files: []*File{Parse(name, data)}}
}

// La garantie de base : lire puis réécrire sans modification donne le même fichier, à l'octet près.
func TestRoundTrip(t *testing.T) {
	for _, path := range fixtures(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, _ := os.ReadFile(path)
			if got := Parse(path, data).Bytes(); !bytes.Equal(got, data) {
				t.Fatalf("aller-retour différent :\n--- lu ---\n%q\n--- réécrit ---\n%q", data, got)
			}
		})
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{"", "\n", "Host a\n", "Host a\r\n  User b", "#x\n\n\tHost=a b\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		file := Parse("fuzz", []byte(s))
		if got := string(file.Bytes()); got != s {
			t.Fatalf("aller-retour différent : %q → %q", s, got)
		}
	})
}

func TestHostsRealistic(t *testing.T) {
	c := load(t, "realistic.conf")
	var aliases []string
	for _, h := range c.Hosts() {
		aliases = append(aliases, h.Alias)
	}
	want := []string{"VM-OPS-PROD", "ssh-static", "ssh-nova-prod1", "ssh-nova-prod2", "ssh-nova-rec1", "ssh-nova-rec2", "github.com"}
	if !reflect.DeepEqual(aliases, want) {
		t.Fatalf("alias = %v, attendu %v", aliases, want)
	}
	h, ok := c.Find("SSH-NOVA-REC1")
	if !ok {
		t.Fatal("Find doit être insensible à la casse")
	}
	if h.HostName != "10.200.1.209" || h.User != "ec2-user" || h.IdentityFile != "~/.ssh/id_rsa_recette" || h.Port != "" {
		t.Fatalf("ssh-nova-rec1 mal lu : %+v", h)
	}
	gh, _ := c.Find("github.com")
	if !reflect.DeepEqual(gh.Block.Comments, []string{" GitHub perso (clé par défaut)"}) {
		t.Fatalf("commentaire attaché = %q", gh.Block.Comments)
	}
}

func TestParseTricky(t *testing.T) {
	c := load(t, "tricky.conf")
	f := c.Files[0]

	if len(f.Preamble) != 2 || f.Preamble[0].Key != "Include" || f.Preamble[1].Key != "ServerAliveInterval" {
		t.Fatalf("préambule = %+v", f.Preamble)
	}

	b, ok := c.Find("bastion")
	if !ok {
		t.Fatal("bastion introuvable (mot-clé « host » en minuscules)")
	}
	if b.HostName != "bastion.example.com" || b.User != "admin" || b.IdentityFile != "~/.ssh/ma clé" {
		t.Fatalf("bastion mal lu : %+v", b)
	}
	if b.Meta.Cluster != "infra" || !reflect.DeepEqual(b.Meta.Tags, []string{"prod", "bastion"}) {
		t.Fatalf("meta = %+v", b.Meta)
	}
	if len(b.Block.Comments) != 2 {
		t.Fatalf("commentaires attachés = %q (le commentaire séparé par une ligne vide ne compte pas)", b.Block.Comments)
	}

	w1, _ := c.Find("web1")
	w2, _ := c.Find("web2")
	if !w1.Shared || !w2.Shared || w1.Block != w2.Block || w2.Port != "2222" {
		t.Fatalf("web1/web2 doivent partager le bloc : %+v %+v", w1, w2)
	}

	// Match et « Host * » ne sont pas des hôtes.
	if n := len(c.Hosts()); n != 3 {
		t.Fatalf("%d hôtes, attendu 3 (bastion, web1, web2)", n)
	}
	last := f.Blocks[len(f.Blocks)-1]
	if inc := last.Directives[2]; inc.Key != "Include" || !reflect.DeepEqual(inc.Args, []string{"config.d/late"}) {
		t.Fatalf("commentaire en fin de ligne mal géré : %+v", inc)
	}
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string][]string{
		`a b`:               {"a", "b"},
		`"a b" c`:           {"a b", "c"},
		`'x y'`:             {"x y"},
		`a\ b`:              {"a b"},
		`"a \" b"`:          {`a " b`},
		`a # commentaire`:   {"a"},
		`a#b`:               {"a#b"},
		`  `:                nil,
		`~/.ssh/id_ed25519`: {"~/.ssh/id_ed25519"},
	} {
		if got := splitArgs(in); !reflect.DeepEqual(got, want) {
			t.Errorf("splitArgs(%q) = %q, attendu %q", in, got, want)
		}
	}
}

// Chaque modification est comparée à un fichier .golden (go test -update pour les régénérer).
func TestEdits(t *testing.T) {
	cases := []struct {
		name, fixture string
		edit          func(*Config) error
	}{
		{"add-after-cluster", "realistic.conf", func(c *Config) error {
			return c.AddHost(HostEntry{Alias: "ssh-nova-prod3", HostName: "10.200.0.195", User: "ec2-user", IdentityFile: "~/.ssh/id_rsa_prod"}, "ssh-nova-prod2", nil)
		}},
		{"add-at-end-with-meta", "realistic.conf", func(c *Config) error {
			return c.AddHost(HostEntry{Alias: "ssh-ex-n8n", HostName: "10.5.7.66", User: "example", Port: "2222", Meta: Meta{Tags: []string{"outils"}}}, "", nil)
		}},
		{"add-to-empty", "empty.conf", func(c *Config) error {
			return c.AddHost(HostEntry{Alias: "a", HostName: "10.0.0.1"}, "", nil)
		}},
		{"add-crlf", "crlf.conf", func(c *Config) error {
			return c.AddHost(HostEntry{Alias: "c", HostName: "10.0.0.3"}, "a", nil)
		}},
		{"set-existing-keeps-style", "tricky.conf", func(c *Config) error {
			if err := c.SetOption("bastion", "user", "root"); err != nil {
				return err
			}
			return c.SetOption("bastion", "HostName", "10.9.9.9")
		}},
		{"set-new-and-remove", "realistic.conf", func(c *Config) error {
			if err := c.SetOption("ssh-nova-rec1", "Port", "2200"); err != nil {
				return err
			}
			return c.SetOption("ssh-static", "Port", "")
		}},
		{"rename", "realistic.conf", func(c *Config) error { return c.RenameHost("ssh-nova-rec2", "ssh-nova-rec9") }},
		{"rename-shared", "tricky.conf", func(c *Config) error { return c.RenameHost("web2", "web3") }},
		{"remove-middle", "realistic.conf", func(c *Config) error { return c.RemoveHost("ssh-nova-prod1") }},
		{"remove-last-with-comment", "realistic.conf", func(c *Config) error { return c.RemoveHost("github.com") }},
		{"remove-first", "realistic.conf", func(c *Config) error { return c.RemoveHost("VM-OPS-PROD") }},
		{"remove-from-shared", "tricky.conf", func(c *Config) error { return c.RemoveHost("web1") }},
		{"remove-with-meta", "tricky.conf", func(c *Config) error { return c.RemoveHost("bastion") }},
		{"meta-add", "realistic.conf", func(c *Config) error {
			return c.SetMeta("ssh-nova-prod1", Meta{Cluster: "nova-prod", Tags: []string{"prod"}})
		}},
		{"meta-update-and-clear", "tricky.conf", func(c *Config) error {
			if err := c.SetMeta("bastion", Meta{Cluster: "socle"}); err != nil {
				return err
			}
			return c.SetMeta("bastion", Meta{})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := load(t, tc.fixture)
			if err := tc.edit(c); err != nil {
				t.Fatal(err)
			}
			got := c.Files[0].Bytes()
			golden := filepath.Join("testdata", "edits", tc.name+".golden")
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (lance go test -update)", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("résultat différent du golden %s :\n%s", golden, got)
			}
			// Le résultat doit lui aussi se relire à l'identique.
			if again := Parse("x", got).Bytes(); !bytes.Equal(again, got) {
				t.Fatal("le résultat ne fait pas un aller-retour propre")
			}
		})
	}
}

func TestEditErrors(t *testing.T) {
	c := load(t, "tricky.conf")
	if err := c.SetOption("web1", "User", "x"); !errors.Is(err, ErrSharedBlock) {
		t.Errorf("SetOption sur un bloc partagé : %v", err)
	}
	if err := c.AddHost(HostEntry{Alias: "BASTION"}, "", nil); !errors.Is(err, ErrExists) {
		t.Errorf("doublon : %v", err)
	}
	if err := c.AddHost(HostEntry{Alias: "a b"}, "", nil); !errors.Is(err, ErrInvalidName) {
		t.Errorf("nom invalide : %v", err)
	}
	if err := c.RenameHost("bastion", "web1"); !errors.Is(err, ErrExists) {
		t.Errorf("renommage vers un nom pris : %v", err)
	}
	if err := c.RemoveHost("inconnu"); !errors.Is(err, ErrNotFound) {
		t.Errorf("hôte inconnu : %v", err)
	}
	if c.Files[0].Dirty() {
		t.Error("une opération refusée ne doit rien modifier")
	}
}

func TestLoadIncludes(t *testing.T) {
	home := t.TempDir()
	ssh := filepath.Join(home, ".ssh")
	write(t, filepath.Join(ssh, "config"), "Include config.d/*\nInclude ~/.ssh/config\n\nHost main\n    HostName 1.1.1.1\n    Include nested\n")
	write(t, filepath.Join(ssh, "config.d", "b.conf"), "Host b\n    HostName 2.2.2.2\nHost main\n    HostName 9.9.9.9\n")
	write(t, filepath.Join(ssh, "config.d", "a.conf"), "Host a\n    HostName 3.3.3.3\n")
	write(t, filepath.Join(ssh, "nested"), "Host n\n")
	if err := os.Mkdir(filepath.Join(ssh, "config.d", "dossier"), 0o700); err != nil {
		t.Fatal(err)
	}

	c, err := Load("~/.ssh/config", Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range c.Files {
		names = append(names, filepath.Base(f.Path))
	}
	if want := []string{"config", "a.conf", "b.conf", "nested"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("fichiers = %v, attendu %v", names, want)
	}
	if m, _ := c.Find("main"); m.HostName != "1.1.1.1" {
		t.Errorf("le premier « Host main » doit gagner, eu %q", m.HostName)
	}
	if len(c.Hosts()) != 4 {
		t.Errorf("hôtes = %d, attendu 4", len(c.Hosts()))
	}
	joined := strings.Join(c.Warnings, "\n")
	if !strings.Contains(joined, "en boucle") || !strings.Contains(joined, "dans un bloc") {
		t.Errorf("avertissements = %q", c.Warnings)
	}

	if _, err := Load(filepath.Join(home, "absent"), Options{Home: home}); err != nil {
		t.Errorf("un fichier principal absent doit donner une config vide : %v", err)
	}
}

func TestSave(t *testing.T) {
	home := t.TempDir()
	real := filepath.Join(home, "dotfiles", "ssh_config")
	link := filepath.Join(home, ".ssh", "config")
	write(t, real, "Host a\n    HostName 10.0.0.1\n")
	if err := os.Chmod(real, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(home, "backups")
	opts := SaveOptions{BackupDir: backups, Now: func() time.Time { return time.Date(2026, 11, 30, 14, 30, 5, 0, time.UTC) }}

	c, err := Load(link, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if written, err := c.Save(opts); err != nil || len(written) != 0 {
		t.Fatalf("rien à écrire : %v %v", written, err)
	}
	if err := c.SetOption("a", "User", "root"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Save(opts); err != nil {
		t.Fatal(err)
	}

	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("le lien symbolique doit être conservé")
	}
	got, _ := os.ReadFile(real)
	if string(got) != "Host a\n    HostName 10.0.0.1\n    User root\n" {
		t.Fatalf("contenu écrit = %q", got)
	}
	if st, _ := os.Stat(real); st.Mode().Perm() != 0o640 {
		t.Errorf("permissions = %v, attendu 0640", st.Mode().Perm())
	}
	bak, _ := os.ReadFile(filepath.Join(backups, "dotfiles_ssh_config.20261130-143005.000"))
	if string(bak) != "Host a\n    HostName 10.0.0.1\n" {
		t.Fatalf("sauvegarde = %q", bak)
	}

	// Modification externe entre la lecture et l'écriture : refus, fichier intact.
	if err := c.SetOption("a", "Port", "22"); err != nil {
		t.Fatal(err)
	}
	write(t, real, "Host a\n    HostName 10.0.0.2\n")
	if _, err := c.Save(opts); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("attendu ErrChangedOnDisk, eu %v", err)
	}
	if got, _ := os.ReadFile(real); string(got) != "Host a\n    HostName 10.0.0.2\n" {
		t.Fatal("le fichier modifié ailleurs ne doit pas être écrasé")
	}

	// ~/.ssh/config : la sauvegarde n'est pas un fichier caché.
	sshCfg := filepath.Join(home, ".ssh", "vrai")
	write(t, sshCfg, "Host z\n")
	f := Parse(sshCfg, []byte("Host z\n"))
	if err := f.SetOption("z", "User", "u"); err != nil {
		t.Fatal(err)
	}
	if err := f.Save(opts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(backups, "ssh_vrai.20261130-143005.000")); err != nil {
		t.Errorf("sauvegarde visible attendue : %v", err)
	}

	if err := Parse(real, nil).Save(SaveOptions{}); err == nil {
		t.Error("BackupDir doit être obligatoire")
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
