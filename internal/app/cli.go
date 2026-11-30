package app

import (
	"fmt"
	"io"
)

const usage = "usage : hop [check [~/.ssh/config] | --version]"

// Main exécute la commande décrite par args et renvoie le code de sortie du processus.
//
//	hop             l'interface (relancée dans le tmux de Hop si possible)
//	hop check [f]   lit la configuration, liste les hôtes, vérifie la réécriture
//	hop --version   la version
func Main(args []string, version string, stdout, stderr io.Writer) int {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "-v", "--version", "version":
		fmt.Fprintln(stdout, "hop", version)
		return 0
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usage)
		return 0
	case "check":
		path := DefaultConfig
		if len(args) > 1 {
			path = args[1]
		}
		return exitCode(Check(stdout, path, localUser()), stderr)
	case "":
		env, err := LoadEnv()
		if err != nil {
			return exitCode(err, stderr)
		}
		return exitCode(Start(env, DefaultConfig, stderr), stderr)
	}
	fmt.Fprintln(stderr, usage)
	return 2
}

func exitCode(err error, stderr io.Writer) int {
	if err != nil {
		fmt.Fprintln(stderr, "hop :", err)
		return 1
	}
	return 0
}
