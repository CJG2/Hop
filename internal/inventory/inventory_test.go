package inventory

import (
	"reflect"
	"testing"

	"github.com/CJG2/Hop/internal/sshconfig"
)

const conf = `Host VM-OPS-PROD
    HostName 10.88.7.80
    User example

Host ssh-static
    HostName 10.88.7.71

Host ssh-ex-n8n
    HostName 10.5.7.66

Host ssh-nova-prod1
    HostName 10.200.0.193
    User ec2-user

Host ssh-nova-rec1
    HostName 10.200.1.209
    User ec2-user

Host ssh-nova-prod2
    HostName 10.200.0.194
    User ec2-user

Host ssh-nova-rec2
    HostName 10.200.1.210
    User ec2-user

Host db1
    HostName 10.0.0.1

# hop: cluster=nova-prod tags=prod
Host bastion-prod
    HostName 10.0.0.9

# hop: cluster=-
Host ssh-nova-rec9
    HostName 10.200.1.250

# hop: tags=outils,perso
Host github.com
    User git
`

func build(t *testing.T) *Inventory {
	t.Helper()
	c := &sshconfig.Config{Files: []*sshconfig.File{sshconfig.Parse("config", []byte(conf))}}
	return Build(c.Hosts(), "carlos")
}

func names(inv *Inventory) map[string][]string {
	out := map[string][]string{}
	for _, c := range inv.Clusters {
		for _, h := range c.Hosts {
			out[c.Name] = append(out[c.Name], h.Alias)
		}
	}
	return out
}

func TestBuild(t *testing.T) {
	inv := build(t)
	want := map[string][]string{
		"nova-prod": {"ssh-nova-prod1", "ssh-nova-prod2", "bastion-prod"},
		"nova-rec":  {"ssh-nova-rec1", "ssh-nova-rec2"},
		SoloName: {"VM-OPS-PROD", "ssh-static", "ssh-ex-n8n", "db1", "ssh-nova-rec9", "github.com"},
	}
	if got := names(inv); !reflect.DeepEqual(got, want) {
		t.Fatalf("regroupement = %v\nattendu %v", got, want)
	}
	var order []string
	for _, c := range inv.Clusters {
		order = append(order, c.Name)
	}
	if !reflect.DeepEqual(order, []string{"nova-prod", "nova-rec", SoloName}) {
		t.Fatalf("ordre = %v (« sans cluster » doit être dernier)", order)
	}
	// Tags d'un cluster = tags communs à tous ses nœuds (bastion-prod est seul à avoir #prod).
	if len(inv.Clusters[0].Tags) != 0 {
		t.Errorf("tags de nova-prod = %v", inv.Clusters[0].Tags)
	}
	if inv.RealClusters() != 2 || len(inv.Hosts()) != 11 {
		t.Errorf("compte : %d clusters, %d hôtes", inv.RealClusters(), len(inv.Hosts()))
	}
	static := inv.Clusters[2].Hosts[1]
	if static.User != "carlos" || static.PortOrDefault() != "22" || static.Line != 5 {
		t.Errorf("valeurs par défaut : %+v", static)
	}
	if gh := inv.Clusters[2].Hosts[5]; gh.Addr() != "github.com" {
		t.Errorf("Addr sans HostName = %q", gh.Addr())
	}
}

func TestStem(t *testing.T) {
	for in, want := range map[string]string{
		"ssh-nova-prod1": "nova-prod", "ssh-nova-rec12": "nova-rec", "web-02": "web", "node_3": "node",
		"db1": "db", "SSH-Front2": "Front",
		"ssh-static": "", "VM-OPS-PROD": "", "123": "", "ssh-4": "ssh",
	} {
		got, ok := Stem(in)
		if got != want || ok != (want != "") {
			t.Errorf("Stem(%q) = %q, %v ; attendu %q", in, got, ok, want)
		}
	}
}

func TestMatch(t *testing.T) {
	inv := build(t)
	prod, rec, solo := inv.Clusters[0], inv.Clusters[1], inv.Clusters[2]
	gh := solo.Hosts[5]
	novaRec1 := rec.Hosts[0]

	for _, tc := range []struct {
		q    string
		h    *Host
		want bool
	}{
		{"nova-rec1", novaRec1, true},
		{"10.200.1", novaRec1, true},
		{"@ec2", novaRec1, true},
		{"@ec2", gh, false},
		{"#outils", gh, true},
		{"#out", gh, true},
		{"#perso", novaRec1, false},
		{"zzz", novaRec1, false},
	} {
		if got := MatchHost(tc.h, tc.q); got != tc.want {
			t.Errorf("MatchHost(%s, %q) = %v", tc.h.Alias, tc.q, got)
		}
	}
	rec.Tags = []string{"recette"}
	if !MatchCluster(prod, "nova-pr") || !MatchCluster(rec, "#rec") || MatchCluster(prod, "#prod") {
		t.Error("MatchCluster nom/tag")
	}
	if !MatchHost(prod.Hosts[2], "#prod") {
		t.Error("le tag propre à bastion-prod se cherche sur l'hôte")
	}
	if MatchCluster(solo, "sans") {
		t.Error("« sans cluster » ne doit pas être trouvé par la recherche")
	}
}
