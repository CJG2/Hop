// Commande hop. Pour l'instant (étape 0) seule « hop check » existe : elle lit la
// configuration SSH, liste les hôtes trouvés et vérifie que Hop sait la réécrire à
// l'identique. Elle n'écrit rien sur le disque.
package main

import (
	"bytes"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/CJG2/Hop/internal/sshconfig"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] != "check" {
		fmt.Fprintln(os.Stderr, "usage : hop check [~/.ssh/config]")
		os.Exit(2)
	}
	path := "~/.ssh/config"
	if len(args) > 1 {
		path = args[1]
	}
	if err := check(path); err != nil {
		fmt.Fprintln(os.Stderr, "hop :", err)
		os.Exit(1)
	}
}

func check(path string) error {
	c, err := sshconfig.Load(path, sshconfig.Options{})
	if err != nil {
		return err
	}

	ok := true
	fmt.Println("Fichiers :")
	for _, f := range c.Files {
		data, err := os.ReadFile(f.Path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		status := "aller-retour identique"
		if !bytes.Equal(f.Bytes(), data) {
			status = "ÉCHEC : la réécriture diffère de l'original"
			ok = false
		}
		fmt.Printf("  %s (%d blocs) : %s\n", f.Path, len(f.Blocks), status)
	}

	fmt.Println("\nHôtes :")
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "  ALIAS\tHOSTNAME\tUSER\tPORT\tCLÉ\tHOP")
	for _, h := range c.Hosts() {
		meta := ""
		if !h.Meta.IsZero() {
			meta = h.Meta.String()
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", h.Alias, dash(h.HostName), dash(h.User), dash(h.Port), dash(h.IdentityFile), meta)
	}
	w.Flush()

	for _, warn := range c.Warnings {
		fmt.Println("attention :", warn)
	}
	if !ok {
		return fmt.Errorf("la configuration ne peut pas être réécrite sans perte")
	}
	return nil
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
