package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/CJG2/Hop/internal/inventory"
	"github.com/CJG2/Hop/internal/sshconfig"
)

// ErrLossy : Hop ne saurait pas réécrire la configuration à l'identique.
var ErrLossy = errors.New("la configuration ne peut pas être réécrite sans perte")

// Check lit la configuration, vérifie que chaque fichier se réécrit à l'octet près et
// liste les hôtes par cluster. N'écrit rien sur le disque.
func Check(w io.Writer, path, user string) error {
	cfg, err := sshconfig.Load(path, sshconfig.Options{})
	if err != nil {
		return err
	}
	lossless, err := checkFiles(w, cfg)
	if err != nil {
		return err
	}
	listHosts(w, inventory.Build(cfg.Hosts(), user))
	for _, warn := range cfg.Warnings {
		fmt.Fprintln(w, "attention :", warn)
	}
	if !lossless {
		return ErrLossy
	}
	return nil
}

// checkFiles affiche, pour chaque fichier, si l'aller-retour lecture / écriture est exact.
func checkFiles(w io.Writer, cfg *sshconfig.Config) (bool, error) {
	ok := true
	fmt.Fprintln(w, "Fichiers :")
	for _, f := range cfg.Files {
		data, err := os.ReadFile(f.Path)
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		status := "aller-retour identique"
		if !bytes.Equal(f.Bytes(), data) {
			status, ok = "ÉCHEC : la réécriture diffère de l'original", false
		}
		fmt.Fprintf(w, "  %s (%d blocs) : %s\n", f.Path, len(f.Blocks), status)
	}
	return ok, nil
}

func listHosts(w io.Writer, inv *inventory.Inventory) {
	fmt.Fprintln(w, "\nHôtes :")
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "  CLUSTER\tALIAS\tHOSTNAME\tUSER\tPORT\tCLÉ")
	for _, c := range inv.Clusters {
		for _, h := range c.Hosts {
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\t%s\n", c.Name, h.Alias, h.Addr(), h.User, h.PortOrDefault(), orDash(h.IdentityFile))
		}
	}
	tw.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
