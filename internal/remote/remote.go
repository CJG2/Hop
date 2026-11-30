// Package remote lance les commandes ssh de Hop : `docker ps` en arrière-plan,
// `docker exec` et `docker logs` en interactif.
//
// Toutes passent par le binaire ssh du système (donc par ~/.ssh/config, l'agent, les
// clés…) et partagent une connexion maître par hôte (ControlMaster), pour que les appels
// suivants soient quasi instantanés. Hop ne modifie jamais les conteneurs.
package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CJG2/Hop/internal/docker"
)

// Runner fabrique et lance les commandes ssh.
type Runner struct {
	SSH        string        // binaire ssh (défaut « ssh »)
	ControlDir string        // répertoire des sockets ControlMaster
	Timeout    time.Duration // délai max d'un docker ps (défaut 20 s)
	Persist    string        // durée de vie de la connexion maître inutilisée (défaut 10m)
}

// New prépare un Runner dont les sockets vont dans dir. Les sockets Unix sont limités
// à ~104 caractères sur macOS : si le chemin est trop long, on se replie sur /tmp.
func New(dir string) *Runner {
	if len(dir)+1+40 > 100 { // %C donne un hash de 40 caractères
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("hop-%d", os.Getuid()))
		if len(dir)+41 > 100 {
			dir = fmt.Sprintf("/tmp/hop-%d", os.Getuid())
		}
	}
	return &Runner{SSH: "ssh", ControlDir: dir, Timeout: 20 * time.Second, Persist: "10m"}
}

func (r *Runner) control() []string {
	return []string{"-o", "ControlPath=" + filepath.Join(r.ControlDir, "%C")}
}

// psFormat ne demande que les champs utiles, en JSON. Surtout pas '{{json .}}' : il
// calcule aussi la taille disque de chaque conteneur, ce qui prend ~35 s sur un nœud ECS
// (mesuré sur ssh-nova-rec1) contre 0,04 s ici.
const psFormat = `{"ID":{{json .ID}},"Image":{{json .Image}},"Names":{{json .Names}},` +
	`"Status":{{json .Status}},"Ports":{{json .Ports}},"Labels":{{json .Labels}},"Command":{{json .Command}}}`

// script détecte comment parler à docker, puis liste les conteneurs. La première ligne
// de sortie dit ce qui a été trouvé ; les suivantes sont le JSON de docker ps.
const script = `if ! command -v docker >/dev/null 2>&1; then echo HOP_NODOCKER; exit 0; fi
if docker ps -q >/dev/null 2>&1; then echo HOP_DOCKER=direct; exec docker ps --format '` + psFormat + `'; fi
if sudo -n docker ps -q >/dev/null 2>&1; then echo HOP_DOCKER=sudo; exec sudo -n docker ps --format '` + psFormat + `'; fi
echo HOP_DENIED`

// Erreurs « définitives » : inutile de réessayer automatiquement.
const (
	NoDocker = "docker n’est pas installé"
	Denied   = "docker inaccessible : ni accès direct, ni sudo sans mot de passe"
	NoShell  = "pas de shell distant utilisable"
)

// DockerPS liste les conteneurs de l'hôte. Une erreur signifie que l'hôte n'a pas pu
// être interrogé (connexion, authentification…) ; un hôte sans docker renvoie un
// Snapshot avec Unavailable rempli.
func (r *Runner) DockerPS(ctx context.Context, alias string) (*docker.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	if err := r.master(ctx, alias); err != nil {
		return nil, err
	}
	args := append(r.control(), "-o", "BatchMode=yes", "-o", "ControlMaster=no", "--", alias, script)
	cmd := exec.CommandContext(ctx, r.SSH, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, errors.New("délai dépassé")
	}
	var exitErr *exec.ExitError
	if err != nil && (!errors.As(err, &exitErr) || exitErr.ExitCode() == 255) {
		return nil, sshError(stderr.Bytes(), err)
	}
	snap, err := parseOutput(stdout.Bytes(), time.Now())
	if err == nil && snap.Unavailable != "" {
		// Rien à faire sur cet hôte (GitHub…) : inutile de garder la connexion ouverte.
		_ = exec.Command(r.SSH, append(r.control(), "-O", "exit", "--", alias)...).Run()
	}
	return snap, err
}

// master s'assure qu'une connexion maître existe. Elle est lancée à part (-f -N), sans
// tube vers Hop : sinon le maître, qui reste en arrière-plan, garderait nos tubes
// ouverts et la lecture de la sortie ne se terminerait jamais.
func (r *Runner) master(ctx context.Context, alias string) error {
	if err := os.MkdirAll(r.ControlDir, 0o700); err != nil {
		return err
	}
	check := exec.CommandContext(ctx, r.SSH, append(r.control(), "-O", "check", "--", alias)...)
	if check.Run() == nil {
		return nil
	}
	errFile, err := os.CreateTemp("", "hop-ssh-*.log")
	if err != nil {
		return err
	}
	defer os.Remove(errFile.Name())
	defer errFile.Close()
	args := append(r.control(),
		"-o", "BatchMode=yes", "-o", "ConnectTimeout=5",
		"-o", "ControlMaster=yes", "-o", "ControlPersist="+r.Persist,
		"-f", "-N", "--", alias)
	cmd := exec.CommandContext(ctx, r.SSH, args...)
	cmd.Stderr = errFile // un fichier, pas un tube : le maître peut le garder sans rien bloquer
	if err := cmd.Run(); err != nil {
		msg, _ := os.ReadFile(errFile.Name())
		return sshError(msg, err)
	}
	return nil
}

func parseOutput(out []byte, now time.Time) (*docker.Snapshot, error) {
	first, rest, _ := bytes.Cut(out, []byte("\n"))
	snap := &docker.Snapshot{At: now}
	switch marker := strings.TrimSpace(string(first)); marker {
	case "HOP_NODOCKER":
		snap.Unavailable = NoDocker
	case "HOP_DENIED":
		snap.Unavailable = Denied
	case "HOP_DOCKER=direct", "HOP_DOCKER=sudo":
		snap.Sudo = marker == "HOP_DOCKER=sudo"
		cs, err := docker.ParsePS(rest)
		if err != nil {
			return nil, err
		}
		snap.Containers = cs
	default:
		// Pas notre script : hôte sans shell (GitHub, appliance…).
		snap.Unavailable = NoShell
	}
	return snap, nil
}

// sshError garde la dernière ligne utile de stderr : « ssh: connect to host … timed out ».
func sshError(stderr []byte, err error) error {
	lines := strings.Split(strings.TrimSpace(string(stderr)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return errors.New(l)
		}
	}
	return err
}

// ---------- commandes interactives ----------

// Session renvoie les arguments ssh d'une session interactive sur l'hôte. Elle réutilise
// la connexion maître si elle existe, sinon se connecte normalement.
func (r *Runner) Session(alias string) []string {
	return append(r.control(), "-o", "ControlMaster=no", "--", alias)
}

// Exec renvoie les arguments ssh pour un shell dans le conteneur (bash s'il existe, sinon sh).
func (r *Runner) Exec(alias string, sudo bool, id string) []string {
	remote := dockerCmd(sudo) + " exec -it " + id + ` sh -c 'if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi'`
	return append(append([]string{"-t"}, r.control()...), "-o", "ControlMaster=no", "--", alias, remote)
}

// Logs renvoie les arguments ssh pour suivre les logs du conteneur (Ctrl+C pour arrêter).
func (r *Runner) Logs(alias string, sudo bool, id string) []string {
	remote := dockerCmd(sudo) + " logs -f --tail 200 " + id
	return append(append([]string{"-t"}, r.control()...), "-o", "ControlMaster=no", "--", alias, remote)
}

// ExecLine est la commande lisible copiée par « y » sur un conteneur.
func ExecLine(alias string, sudo bool, id string) string {
	return "ssh -t " + alias + " " + dockerCmd(sudo) + " exec -it " + id + " sh"
}

func dockerCmd(sudo bool) string {
	if sudo {
		return "sudo docker"
	}
	return "docker"
}
