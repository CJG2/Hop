// Commande hop : client SSH en TUI. Toute la logique est dans internal/app.
package main

import (
	"os"

	"github.com/CJG2/Hop/internal/app"
)

// version est fixée à la compilation (make install : -ldflags "-X main.version=…").
var version = "dev"

func main() {
	os.Exit(app.Main(os.Args[1:], version, os.Stdout, os.Stderr))
}
