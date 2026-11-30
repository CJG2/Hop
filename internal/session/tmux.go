// Package session ouvre les sessions SSH dans des onglets, grâce à un serveur tmux dédié
// à Hop (socket « hop », configuration propre : ~/.tmux.conf n'est ni lu ni modifié).
//
//   - fenêtre « hop » : la liste ; chaque session (ssh, docker exec, logs) a sa fenêtre ;
//   - Ctrl+G : de la liste vers la dernière session, et de toute session vers la liste ;
//   - Alt+1…9 : onglet n ; Alt+0 : la liste ;
//   - fermer le terminal ne ferme rien : relancer `hop` retrouve les sessions.
package session

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	Socket    = "hop" // tmux -L hop
	Name      = "hop" // nom de la session tmux et de la fenêtre de la liste
	keyOption = "@hop_key"
	// EnvInner est posé dans la fenêtre de la liste : Hop sait qu'il tourne dans son tmux.
	EnvInner = "HOP_INNER"
)

// Tmux pilote le serveur tmux de Hop.
type Tmux struct {
	Bin    string // binaire tmux (défaut « tmux »)
	Socket string // nom du socket (-L)
}

func New() *Tmux { return &Tmux{Bin: "tmux", Socket: Socket} }

func (t *Tmux) cmd(args ...string) *exec.Cmd {
	c := exec.Command(t.Bin, append([]string{"-L", t.Socket}, args...)...)
	c.Env = withoutTMUX(os.Environ())
	return c
}

func (t *Tmux) run(args ...string) (string, error) {
	var out, errb bytes.Buffer
	c := t.cmd(args...)
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// window est une fenêtre de session (hors liste).
type window struct {
	id, key string
}

func (t *Tmux) windows() ([]window, error) {
	out, err := t.run("list-windows", "-t", Name+":", "-F", "#{window_id}\t#{window_name}\t#{"+keyOption+"}")
	if err != nil {
		return nil, err
	}
	var ws []window
	for _, l := range strings.Split(out, "\n") {
		parts := strings.SplitN(l, "\t", 3)
		if len(parts) == 3 && parts[2] != "" {
			ws = append(ws, window{id: parts[0], key: parts[2]})
		}
	}
	return ws, nil
}

// Icônes d'onglet par type de session, et leur couleur (comme le prototype).
var icons = map[string][2]string{
	"host": {"●", "#4ade80"},
	"exec": {"▣", "#7dd3fc"},
	"logs": {"≡", "#7dd3fc"},
}

// Open affiche la session identifiée par key : la fenêtre existante si elle est encore
// ouverte, sinon une nouvelle fenêtre nommée name qui exécute argv. kind (host, exec,
// logs) choisit l'icône de l'onglet.
func (t *Tmux) Open(key, kind, name string, argv []string) error {
	ws, err := t.windows()
	if err != nil {
		return err
	}
	for _, w := range ws {
		if w.key == key {
			_, err := t.run("select-window", "-t", w.id)
			return err
		}
	}
	// Création et réglages en une seule commande tmux (séparateur « ; ») : ils
	// s'appliquent avant que la fenêtre puisse disparaître, même si sa commande se
	// termine aussitôt.
	icon := icons[kind]
	args := []string{"new-window", "-t", Name + ":", "-n", name, "--"}
	args = append(args, argv...)
	for _, kv := range [][2]string{{keyOption, key}, {"@hop_icon", icon[0]}, {"@hop_icolor", icon[1]}} {
		args = append(args, ";", "set-option", "-w", kv[0], kv[1])
	}
	_, err = t.run(args...)
	return err
}

// Count renvoie le nombre de sessions ouvertes (sans la liste).
func (t *Tmux) Count() int {
	ws, err := t.windows()
	if err != nil {
		return 0
	}
	return len(ws)
}

// Select affiche l'onglet n (1 = première session). Erreur s'il n'existe pas.
func (t *Tmux) Select(n int) error {
	if _, err := t.run("select-window", "-t", Name+":"+strconv.Itoa(n)); err != nil {
		return fmt.Errorf("pas d’onglet %d", n)
	}
	return nil
}

// Last revient à la dernière session affichée.
func (t *Tmux) Last() error {
	_, err := t.run("last-window", "-t", Name+":")
	return err
}

// KillAll ferme toutes les sessions et Hop lui-même (arrêt du serveur tmux).
func (t *Tmux) KillAll() error {
	_, err := t.run("kill-server")
	return err
}

// ---------- lancement ----------

// Available indique si tmux est installé.
func (t *Tmux) Available() bool {
	_, err := exec.LookPath(t.Bin)
	return err == nil
}

// LaunchArgs renvoie la commande à exécuter (à la place du processus courant) pour
// ouvrir Hop dans son tmux : on rejoint la session existante — les sessions SSH ont
// survécu à la fermeture du terminal — ou on en crée une. exe est le binaire hop.
func (t *Tmux) LaunchArgs(confPath, exe string) ([]string, error) {
	env := []string{"-e", EnvInner + "=1", "-e", "COLORTERM=truecolor"}
	base := []string{t.Bin, "-L", t.Socket}
	if _, err := t.run("has-session", "-t", Name); err != nil {
		args := append(append(base, "-f", confPath, "new-session", "-s", Name, "-n", Name), env...)
		return append(args, "--", exe), nil
	}
	// Serveur déjà là : on recharge la configuration (Hop a pu être mis à jour) et on
	// recrée la fenêtre de la liste si elle a disparu.
	if _, err := t.run("source-file", confPath); err != nil {
		return nil, fmt.Errorf("configuration tmux : %w", err)
	}
	names, err := t.run("list-windows", "-t", Name+":", "-F", "#{window_name}")
	if err != nil {
		return nil, err
	}
	list := strings.Split(names, "\n")
	if !contains(list, Name) {
		args := append(append([]string{"new-window", "-d", "-b", "-t", Name + ":^", "-n", Name}, env...), "--", exe)
		if _, err := t.run(args...); err != nil {
			return nil, err
		}
		list = append(list, Name)
	}
	// La barre d'onglets n'apparaît que s'il y a des sessions.
	status := "off"
	if len(list) > 1 {
		status = "on"
	}
	if _, err := t.run("set-option", "-t", Name, "status", status); err != nil {
		return nil, err
	}
	return append(base, "attach-session", "-t", Name+":"+Name), nil
}

// LaunchEnv est l'environnement du processus tmux lancé : sans TMUX, pour pouvoir
// démarrer Hop depuis une autre session tmux.
func LaunchEnv() []string { return withoutTMUX(os.Environ()) }

func withoutTMUX(env []string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, "TMUX=") && !strings.HasPrefix(e, "TMUX_PANE=") {
			out = append(out, e)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ---------- configuration ----------

// TrueColor indique si le terminal d'où l'on lance Hop affiche les couleurs 24 bits ;
// sinon tmux convertira les couleurs en 256 couleurs.
func TrueColor(env []string) bool {
	get := func(k string) string {
		for _, e := range env {
			if v, ok := strings.CutPrefix(e, k+"="); ok {
				return v
			}
		}
		return ""
	}
	if ct := strings.ToLower(get("COLORTERM")); ct == "truecolor" || ct == "24bit" {
		return true
	}
	switch get("TERM_PROGRAM") {
	case "iTerm.app", "ghostty", "WezTerm", "vscode", "WarpTerminal", "Hyper", "rio", "Tabby":
		return true
	}
	term := get("TERM")
	for _, t := range []string{"kitty", "ghostty", "alacritty", "wezterm", "direct", "foot"} {
		if strings.Contains(term, t) {
			return true
		}
	}
	return false
}

// Config renvoie la configuration du serveur tmux de Hop. rgb : le terminal affiche les
// couleurs 24 bits (voir TrueColor).
func Config(rgb bool) string {
	var b strings.Builder
	b.WriteString(`# Configuration du tmux de Hop — générée à chaque lancement, ne pas modifier.
# Pas de touche préfixe : Ctrl+B et les autres raccourcis restent pour le tmux distant.
# (Sans préfixe, la table « prefix » est inaccessible : inutile de la vider, et
# « unbind-key -a » ferait échouer le rechargement de cette configuration.)
set -g prefix None
set -g mouse off
set -g escape-time 10
# Touches étendues : si le terminal les gère, Ctrl+chiffre arrive sous un code propre
# (sinon Ctrl+3 se confond avec Échap et Ctrl+8 avec Retour arrière : les raccourcis
# Ctrl+1…9 ne se déclenchent alors simplement pas, sans rien casser).
set -s extended-keys on
set -as terminal-features ",*:extkeys"
set -g history-limit 50000
set -g default-terminal "screen-256color"
set -g set-titles on
set -g set-titles-string "hop · #W"
set -g renumber-windows on
set -g base-index 0
set -g remain-on-exit off
set -g detach-on-destroy on
set -g allow-rename off
set -g automatic-rename off
# Fond et texte du prototype, pour la liste comme pour les sessions.
set -g window-style "bg=#121316,fg=#d6d8dc"
set -g window-active-style "bg=#121316,fg=#d6d8dc"

# Ctrl+G : de la liste vers la dernière session, de toute session vers la liste.
# Depuis une session, Ctrl+G puis un chiffre : c'est la liste (Hop) qui lit le chiffre.
# Pas de table de touches tmux ici : tmux y avalerait toute autre touche tapée après Ctrl+G.
bind-key -n C-g if-shell -F "#{==:#{window_name},hop}" "last-window" "select-window -t :=hop"
bind-key -n M-0 select-window -t :=hop
# Maj+← / Maj+→ : onglet précédent / suivant, en boucle (liste comprise), comme
# Ctrl+Tab dans un navigateur. (Ctrl+←/→ et Ctrl+Maj+←/→ sont pris par macOS pour
# changer d'espace : ils n'arrivent jamais au terminal.)
bind-key -n S-Left previous-window
bind-key -n S-Right next-window
`)
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(&b, "bind-key -n M-%d select-window -t :%d\n", i, i)
		fmt.Fprintf(&b, "bind-key -n C-%d select-window -t :%d\n", i, i)
	}
	b.WriteString(`# Défilement dans l'historique d'une session (q pour sortir).
bind-key -n S-PPage copy-mode -eu
bind-key -T copy-mode q send-keys -X cancel
bind-key -T copy-mode Escape send-keys -X cancel
bind-key -T copy-mode PPage send-keys -X page-up
bind-key -T copy-mode NPage send-keys -X page-down
bind-key -T copy-mode Up send-keys -X scroll-up
bind-key -T copy-mode Down send-keys -X scroll-down

# Barre d'onglets en haut, comme le prototype : « ◆ hop » puis « 1 ● ssh-nova-rec1 ».
# Masquée tant qu'il n'y a pas de session (les crochets la montrent ou la cachent).
set -g status off
set-hook -g window-linked 'if-shell -F "#{>:#{session_windows},1}" "set-option status on" "set-option status off"'
set-hook -g window-unlinked 'if-shell -F "#{>:#{session_windows},1}" "set-option status on" "set-option status off"'
set -g status-position top
set -g status-interval 0
set -g status-style "bg=#0c0d10,fg=#8b919c"
set -g status-left ""
set -g status-right-length 60
set -g status-right "#[fg=#8b919c]#{?#{==:#W,hop},Maj+←→ onglets · Esc ou Ctrl+G revenir à la session,Ctrl+G liste · Maj+←→ onglets} "
set -g window-status-separator "#[fg=#2c2f36]│"
set -g window-status-format "#[fg=#8b919c]#{?#{==:#W,hop}, ◆ hop , #I #[fg=#{@hop_icolor}]#{@hop_icon}#[fg=#8b919c] #W }"
set -g window-status-current-format "#[bg=#121316]#[fg=#f3f4f6]#[bold]#{?#{==:#W,hop}, #[fg=#2bb3d9]◆#[fg=#f3f4f6] hop , #[fg=#8b919c]#I #[fg=#{@hop_icolor}]#{@hop_icon}#[fg=#f3f4f6] #W }#[default]"
set -g message-style "bg=#1f2937,fg=#f3f4f6"
set -g pane-border-style "fg=#2c2f36"
set -g pane-active-border-style "fg=#2bb3d9"
`)
	if rgb {
		b.WriteString("set -as terminal-features \",*:RGB\"\n")
	}
	return b.String()
}

// WriteConfig écrit la configuration dans path.
func WriteConfig(path string, rgb bool) error {
	if err := os.WriteFile(path+".tmp", []byte(Config(rgb)), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// ---------- commande de session ----------

// Wrap enveloppe une commande ssh dans un petit script shell :
//   - si ssh lui-même échoue (code 255), on attend Entrée pour que l'erreur reste lisible ;
//   - inTmux : à la fin de la session, si son onglet est affiché, on revient à la liste.
func Wrap(sshArgs []string, inTmux bool) []string {
	script := `ssh "$@"; rc=$?
if [ "$rc" -eq 255 ]; then
  printf '\n\033[33mhop › ssh a échoué (code 255). Entrée pour revenir à la liste…\033[0m'
  read -r _
fi
`
	if inTmux {
		script += `if [ "$(tmux -L ` + Socket + ` display-message -p -t "$TMUX_PANE" '#{window_active}' 2>/dev/null)" = 1 ]; then
  tmux -L ` + Socket + ` select-window -t ':=` + Name + `' 2>/dev/null
fi
`
	}
	script += `exit "$rc"`
	return append([]string{"sh", "-c", script, "hop"}, sshArgs...)
}
