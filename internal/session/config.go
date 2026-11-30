package session

import (
	"fmt"
	"os"
	"strings"
)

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
