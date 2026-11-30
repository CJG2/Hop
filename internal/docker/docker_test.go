package docker

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func novaRec1(t *testing.T) []Container {
	t.Helper()
	data, err := os.ReadFile("testdata/nova-rec1.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := ParsePS(data)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func find(cs []Container, id string) Container {
	for _, c := range cs {
		if strings.HasPrefix(c.ID, id) {
			return c
		}
	}
	return Container{}
}

func TestParseAndDerive(t *testing.T) {
	cs := novaRec1(t)
	if len(cs) != 19 {
		t.Fatalf("%d conteneurs, attendu 19", len(cs))
	}
	for _, tc := range []struct {
		id                       string
		svc, env, rev, part, tag string
		label                    string
	}{
		// Labels ECS présents.
		{"4ea741eb6d65", "order-service-back", "recette", "196", "web", "1.92.0", "order-service-back/web"},
		{"7f7ec9ec8d1f", "iam-v2", "recette", "43", "node-backend", "v1.0.2", "iam-v2/node-backend"},
		{"64a0d5ecde52", "rabbitmq", "recette", "24", "rabbitmq", "3.7-management-alpine", "rabbitmq/rabbitmq"},
		// Sans labels : repli sur le nom ecs-…-<hash>.
		{"bcf873b9db33", "kibana", "recette", "9", "kibana", "7.3.1", "kibana/kibana"},
		{"0a134355f9ff", "Grafana", "", "12", "Grafana", "10.4.2", "Grafana/Grafana"},
	} {
		c := find(cs, tc.id)
		got := []string{c.Service, c.Env, c.Rev, c.Part, c.Tag, c.Label()}
		want := []string{tc.svc, tc.env, tc.rev, tc.part, tc.tag, tc.label}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s : %q, attendu %q", tc.id, got, want)
		}
	}
	agent := find(cs, "f619c0ffadb3")
	if !agent.System || agent.Label() != "ecs-agent" || agent.Health() != "healthy" {
		t.Errorf("agent ECS : %+v", agent)
	}
}

func TestStandalone(t *testing.T) {
	cs, err := ParsePS([]byte(`{"ID":"abc","Image":"n8nio/n8n:latest","Names":"n8n","Status":"Up 3 days","Ports":"0.0.0.0:5678->5678/tcp"}` + "\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	c := cs[0]
	if !c.Standalone || c.Label() != "n8n" || c.Tag != "latest" || c.Uptime() != "3 j" || c.PortsShort() != "5678→5678" {
		t.Errorf("conteneur hors ECS : %+v", c)
	}
	if _, err := ParsePS([]byte("pas du json\n")); err == nil {
		t.Error("une ligne invalide doit être signalée")
	}
}

func TestGroups(t *testing.T) {
	groups := GroupContainers(novaRec1(t))
	var names []string
	for _, g := range groups {
		names = append(names, g.Service+"#"+g.Rev)
	}
	want := []string{"kibana#9", "iam-v2#43", "web-store#48", "rabbitmq#24", "partners#25", "order-service#173",
		"Grafana#12", "order-service-back#196", "catalog#9", "système#"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("groupes = %v", names)
	}
	emb := groups[7]
	if emb.Env != "recette" || emb.Tag != "1.92.0" || len(emb.Items) != 3 {
		t.Errorf("order-service-back : %+v", emb)
	}
	if n := len(Flatten(groups)); n != 19 {
		t.Errorf("Flatten = %d", n)
	}
}

func TestUptime(t *testing.T) {
	for status, want := range map[string]string{
		"Up 8 minutes":                 "8 min",
		"Up 6 hours (healthy)":         "6 h",
		"Up About an hour":             "1 h",
		"Up About a minute":            "1 min",
		"Up Less than a second":        "<1 s",
		"Up 1 day":                     "1 j",
		"Up 3 weeks (unhealthy)":       "3 sem.",
		"Up 2 months":                  "2 mois",
		"Restarting (1) 5 seconds ago": "Restarting (1) 5 seconds ago",
	} {
		if got := (Container{Status: status}).Uptime(); got != want {
			t.Errorf("Uptime(%q) = %q, attendu %q", status, got, want)
		}
	}
	if (Container{Status: "Up 3 weeks (unhealthy)"}).Health() != "unhealthy" {
		t.Error("unhealthy")
	}
}

func TestPortsShort(t *testing.T) {
	for in, want := range map[string]string{
		"0.0.0.0:32779->80/tcp, :::32779->80/tcp, 0.0.0.0:32780->443/tcp, :::32780->443/tcp": "32779→80, 32780→443",
		"9000/tcp":        "9000/tcp",
		"[::]:53->53/udp": "53→53/udp",
		"":                "",
	} {
		if got := (Container{Ports: in}).PortsShort(); got != want {
			t.Errorf("PortsShort(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestMatches(t *testing.T) {
	c := find(novaRec1(t), "4ea741eb6d65")
	for _, q := range []string{"order-service-back", "back/web", "98bacf", "dkr.ecr", "1.92.0"} {
		if !c.Matches(q) {
			t.Errorf("%q devrait trouver %s", q, c.Names)
		}
	}
	if c.Matches("kibana") {
		t.Error("faux positif")
	}
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	c := LoadCache(dir)
	at := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	c.Put("SSH-Nova-Rec1", &Snapshot{At: at, Sudo: true, Containers: novaRec1(t)})
	c.Put("github.com", &Snapshot{At: at, Unavailable: "pas de docker"})
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	c2 := LoadCache(dir)
	s := c2.Get("ssh-nova-rec1")
	if s == nil || !s.Sudo || !s.At.Equal(at) || len(s.Containers) != 19 {
		t.Fatalf("snapshot relu : %+v", s)
	}
	// Les champs déduits sont recalculés au chargement.
	if got := find(s.Containers, "4ea741eb6d65").Label(); got != "order-service-back/web" {
		t.Errorf("Label après relecture = %q", got)
	}
	if c2.Get("github.com").Unavailable == "" {
		t.Error("l'indisponibilité doit être gardée")
	}
	if err := os.WriteFile(filepath.Join(dir, "containers.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if LoadCache(dir).Hosts == nil {
		t.Error("un cache illisible donne un cache vide")
	}
}
