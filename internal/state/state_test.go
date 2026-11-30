package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hop")
	s := Load(dir)
	when := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	s.MarkSeen("SSH-Nova-Rec1", when)
	s.SetCollapsed("nova-prod", true)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2 := Load(dir)
	if got, ok := s2.Seen("ssh-nova-rec1"); !ok || !got.Equal(when) {
		t.Errorf("Seen = %v %v", got, ok)
	}
	if !s2.IsCollapsed("Nova-Prod") {
		t.Error("nova-prod doit être replié")
	}
	s2.SetCollapsed("nova-prod", false)
	if s2.IsCollapsed("nova-prod") {
		t.Error("nova-prod doit être déplié")
	}
}

func TestLoadCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := Load(dir); s.LastSeen == nil || s.Collapsed == nil {
		t.Fatal("un état illisible doit donner un état vide utilisable")
	}
}

func TestAgo(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{
		10 * time.Second:     "à l’instant",
		5 * time.Minute:      "il y a 5 min",
		3 * time.Hour:        "il y a 3 h",
		2 * 24 * time.Hour:   "il y a 2 j",
		21 * 24 * time.Hour:  "il y a 3 sem.",
		60 * 24 * time.Hour:  "il y a 2 mois",
		800 * 24 * time.Hour: "il y a 2 an(s)",
	} {
		if got := Ago(now.Add(-d), now); got != want {
			t.Errorf("Ago(-%v) = %q, attendu %q", d, got, want)
		}
	}
	if Ago(time.Time{}, now) != "jamais" {
		t.Error("date nulle")
	}
}
